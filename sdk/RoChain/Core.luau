--!strict
local Inventory = if script then require(script.Parent.Inventory) else require("./Inventory")
local Queue = if script then require(script.Parent.Queue) else require("./Queue")
type Fields = {[string]:string}
export type Result = Queue.Result
export type Handle = Queue.Handle
export type Action = "Reserve" | "Release" | "Issue" | "Sink" | "Mint" | "Burn" | "Increment"
export type Role = "player" | "issuer"
export type Request = {method:string, path:string, body:Fields?, session:string?}
export type Transport = (request:Request) -> (number, any, number?)
export type Client = {
    open: (actor:string) -> Handle,
    market: (actor:string,verb:string,op:string,body:Fields)->Handle,
    balance: (actor:string) -> Handle,
    submit: (actor:string, operationId:string, action:Action, fields:Fields) -> Handle,
    recover: (actor:string, operationId:string) -> Handle,
    forget: (actor:string) -> (),
    inventory: (actor:string) -> typeof(Inventory.new(nil::any,nil::any,nil::any,nil::any))?,
    metrics: () -> {[string]:number},
}
local routes: {[string]:{string}} = {
    Reserve = {"player","coins/reserve/","amount"},
    Release = {"player","coins/release/","holdId"},
    Increment = {"player","counter/","amount"},
    Issue = {"issuer","coins/issue/","amount"},
    Sink = {"issuer","coins/sink/","amount"},
    Mint = {"issuer","assets/mint/","definitionId","definitionVersion","sourceEvent","rewardSlot"},
    Burn = {"issuer","assets/burn/","definitionId","instanceId","expectedVersion"},
}

local function id(v:any):boolean
    return type(v)=="string" and #v>=1 and #v<=64 and string.match(v,"^[%w_%-]+$")~=nil
end
local function decimal(v:any, ceiling:string, zero:boolean?):boolean
    if type(v)~="string" then return false end
    if zero and v=="0" then return true end
    if #v>#ceiling or (#v==#ceiling and v>ceiling) then return false end
    return string.match(v,"^[1-9]%d*$")~=nil
end
local int64="9223372036854775807"
local maxCoin="9007199254740991"

local function intent(role:Role,action:Action,input:any):(Fields?, string?)
    local route=routes[action]
    if not route or route[1]~=role or type(input)~="table" or getmetatable(input)~=nil then return nil,nil end
    local body:Fields={}
    local terms={action :: string}
    for i=3,#route do
        local field=route[i]
        local v=rawget(input,field)
        if field=="amount" then
            if not decimal(v, if action=="Increment" then int64 else maxCoin) then return nil,nil end
        elseif field=="definitionVersion" or field=="rewardSlot" or field=="expectedVersion" then
            if not decimal(v,int64) then return nil,nil end
        elseif not id(v) then return nil,nil end
        body[field]=v
        table.insert(terms,v)
    end
    for k in input do if body[k]==nil then return nil,nil end end
    return table.freeze(body),table.concat(terms,"/")
end

local function malformed():(Result,boolean)
    return {status="error",code="MALFORMED"},true
end

-- Project only recognized fields. Never echo remote error messages or raw bodies.
local function receipt(raw:any,op:string,action:Action?,body:Fields?):(Result,boolean)
    if raw.operationId~=op or not id(raw.transactionId) then return malformed() end
    local fields:Fields={operationId=op,transactionId=raw.transactionId}
    if raw.status=="rejected" then
        if not id(raw.code) then return malformed() end
        return {status="rejected",code=raw.code,data=fields},false
    end
    if raw.status~="committed" then return malformed() end
    if not action and raw.market~=nil then
        if not id(raw.market) or not id(raw.state) then return malformed() end
        for _,key in {"market","state","order","item","total","net","fee","deal","revision","digest","deadline","bps","watch"} do
            if raw[key]~=nil then
                if not id(raw[key]) then return malformed() end
                fields[key]=raw[key]
            end
        end
    elseif action=="Increment" or (not action and raw.value~=nil) then
        if not decimal(raw.value,"1000000") then return malformed() end
        fields.value=raw.value
    elseif action=="Mint" or action=="Burn" or (not action and raw.instanceId~=nil) then
        if not id(raw.instanceId) or not id(raw.definitionId) or not decimal(raw.version,int64) then return malformed() end
        if body and raw.definitionId~=body.definitionId then return malformed() end
        if raw.custody=="held" and (action==nil or action=="Mint") then
            if not decimal(raw.serial,int64) or not decimal(raw.definitionVersion,int64)
                or (body and raw.definitionVersion~=body.definitionVersion) then return malformed() end
            fields.serial,fields.definitionVersion=raw.serial,raw.definitionVersion
        elseif raw.custody~="burned" or action=="Mint" or (body and raw.instanceId~=body.instanceId) then
            return malformed()
        end
        fields.definitionId,fields.instanceId,fields.version,fields.custody=raw.definitionId,raw.instanceId,raw.version,raw.custody
    else
        if raw.currency~="COIN" or not decimal(raw.amount,maxCoin) then return malformed() end
        if body and body.amount and raw.amount~=body.amount then return malformed() end
        if action=="Reserve" and raw.holdId~=op then return malformed() end
        if action=="Release" and body and raw.holdId~=body.holdId then return malformed() end
        if raw.holdId~=nil and not id(raw.holdId) then return malformed() end
        fields.currency,fields.amount="COIN",raw.amount
        if raw.holdId then fields.holdId=raw.holdId end
    end
    return {status="committed",data=fields},false
end

local function response(status:number,raw:any,kind:string,op:string?,action:Action?,body:Fields?):(Result,boolean)
    if status==429 then return {status="error",code="RATE_LIMITED"},true end
    if status==408 or status>=500 then return {status="error",code="RETRY_LATER"},true end
    if status==404 and kind=="receipt" then return {status="pending",code="UNKNOWN_OUTCOME"},false end
    if status==403 then return {status="error",code="RESTRICTED"},false end
    if status==409 then return {status="error",code="INTENT_CONFLICT"},false end
    if status==400 or status==413 then return {status="error",code="INVALID_REQUEST"},false end
    if type(raw)~="table" then return malformed() end
    if kind=="open" then
        if status~=201 or not id(raw.session) or #raw.session~=43 then return malformed() end
        return {status="ok"},false
    end
    if status~=200 then return malformed() end
    if kind=="balance" then
        if raw.currency~="COIN" or not decimal(raw.available,maxCoin,true) or not decimal(raw.held,maxCoin,true) then
            return malformed()
        end
        return {status="ok",data={currency="COIN",available=raw.available,held=raw.held}},false
    end
    return receipt(raw,op :: string,action,body)
end

local Core={}
function Core.new(role:Role,send:Transport,options:Queue.Options,runtime:any):Client
    assert(role=="player" or role=="issuer","unknown role")
    local queue=Queue.new(options,runtime)
    local bags:{[string]:any}={}
    local sessions:{[string]:{token:string?}}={}
    local function request(actor:string,kind:string,op:string?,action:Action?,args:Fields?):Handle
        if not decimal(actor,int64) or (op~=nil and not id(op)) then return queue.immediate("INVALID_REQUEST",nil) end
        local slot=sessions[actor]
        local path,method,priority,signature=kind,"GET",3,kind
        local body:Fields?=nil
        local write=kind=="write"
        if kind=="open" then
            if not slot then slot={};sessions[actor]=slot end
            path,method,priority,body="sessions","POST",2,{userId=actor}
        elseif not slot or not slot.token then return queue.immediate("NO_SESSION",op)
        elseif kind=="balance" then path="coins"
        elseif kind=="receipt" then
            if not op then return queue.immediate("INVALID_REQUEST",nil) end
            path,priority="receipts/"..op,1
        else
            if not op or not action then return queue.immediate("INVALID_REQUEST",nil) end
            local normalized,terms=intent(role,action,args)
            if not normalized or not terms then return queue.immediate("INVALID_REQUEST",op) end
            body,signature=normalized,terms
            path,method,priority=routes[action][2]..op,"POST",2
        end
        local session=slot :: {token:string?}
        local key=actor.."/"..kind.."/"..(op or "")
        local function run(deadline:number)
            if sessions[actor]~=session then return {status="error",code="NO_SESSION"},false,nil end
            local status,raw,waitFor=send({
                method=method,path=path,body=body,
                session=if kind=="open" then nil else session.token,
            })
            local result,retry=response(status,raw,kind,op,action,body)
            if kind=="open" and result.status=="ok" and sessions[actor]==session and runtime.clock()<deadline then
                bags[actor]=nil
                session.token=raw.session
            end
            return result,retry,waitFor
        end
        return queue.submit(key,signature,priority,write,op,run)
    end
    local function market(actor:string,verb:string,op:string,input:Fields):Handle
        local slot=sessions[actor]
        if role~="player" or not slot or not slot.token or not id(op)
            or not table.find({"page","place","cancel","buy","seen","offer","revise","auction","withdraw","accept","bid","watch","mute","remove","chart"},verb) then
            return queue.immediate("INVALID_REQUEST",op)
        end
        local data=table.freeze(table.clone(input))
        local terms={}
        for key,value in data do
            local bundle=(key=="give" or key=="want") and type(value)=="string" and #value<=340 and value:match("^[%w_%,%.%-]+$")~=nil
            if not id(key) or (not bundle and not id(value)) then return queue.immediate("INVALID_REQUEST",op) end
            table.insert(terms,key.."="..value)
        end
        table.sort(terms)
        local signature=verb.."/"..table.concat(terms,"/")
        local token=slot.token
        local function run()
            if sessions[actor]~=slot or token~=slot.token then return {status="error",code="NO_SESSION"},false,nil end
            local status,raw,delay=send({method="POST",path="market/"..verb.."/"..op,body=data,session=token})
            if (verb=="page" or verb=="chart") and status==200 then
                if type(raw)=="table" and type(raw.rows)=="string" and decimal(raw.asOf,int64) then
                    return {status="ok",data={rows=raw.rows,asOf=raw.asOf}},false,nil
                end
                return {status="error",code="MALFORMED"},false,nil
            end
            local r,retry=response(status,raw,"write",op,nil,nil)
            if r.status=="committed" and (not r.data or r.data.market~=verb) then
                return {status="error",code="MALFORMED"},true,nil
            end
            return r,retry,delay
        end
        local read=verb=="page" or verb=="chart"
        return queue.submit(actor.."/market/"..(if read then signature else op),signature,if read then 3 else 2,not read,op,run)
    end
    local function inventory(actor:string)
        local slot=sessions[actor]
        if role~="player" or not slot or not slot.token then return nil end
        if bags[actor] then return bags[actor] end
        local token=slot.token
        local function valid() return sessions[actor]==slot and slot.token==token end
        local function call(verb:string,body:Fields)
            local op=body.operationId
            local key=actor.."/inventory/"..verb.."/"..(body.instanceId or body.cursor).."/"..(op or "")
            local function run()
                if not valid() then return {status="error",code="NO_SESSION"},false,nil end
                local status,raw,waitFor=send({method="POST",path="inventory/"..verb,session=token,body=body})
                if status==200 and verb~="reward" and type(raw)=="table" then
                    return {status="ok",data=raw},false,nil
                end
                local result,retry=response(status,raw,"write",op,"Increment",nil)
                return result,retry,waitFor
            end
            return queue.submit(key,body.leaseId or token,2,true,op,run):await()
        end
        bags[actor]=Inventory.new(call,valid,runtime.clock,function(op)
            return request(actor,"receipt",op):await()
        end)
        return bags[actor]
    end
    return table.freeze({
        market=market,inventory=inventory,
        open=function(actor:string) return request(actor,"open",nil,nil,nil) end,
        balance=function(actor:string) return request(actor,"balance",nil,nil,nil) end,
        recover=function(actor:string,op:string) return request(actor,"receipt",op,nil,nil) end,
        submit=function(actor:string,op:string,action:Action,args:Fields) return request(actor,"write",op,action,args) end,
        forget=function(actor:string) sessions[actor]=nil;bags[actor]=nil end,
        metrics=queue.metrics,
    })
end
return Core
