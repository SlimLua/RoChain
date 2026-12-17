--!strict
-- Server-owned cache. Persist references only. No saved entry confers use.
local Inventory={}
type Fields={[string]:string}
type Item={instanceId:string,definitionId:string,version:string,serial:string}
type Lease={id:string,untilTime:number}
local function id(x:any):boolean
    return type(x)=="string" and #x<=64 and x:match("^[%w_%-]+$")~=nil
end
local function positive(x:any):boolean
    return type(x)=="string" and #x<=19 and x:match("^[1-9]%d*$")~=nil
end
local function nextCursor(value:string):string
    local prefix=value:gsub("9+$","")
    local tail=string.rep("0",#value-#prefix)
    if prefix=="" then return "1"..tail end
    return prefix:sub(1,-2)..tostring((tonumber(prefix:sub(-1))::number) + 1)..tail
end

function Inventory.new(call:(string,Fields)->any,valid:()->boolean,clock:()->number,recover:(string)->any)
    local items:{[string]:Item}={}
    local leases:{[string]:Lease}={}
    local busy:{[string]:boolean}={}
    local generation:string?=nil
    local cursor="0"
    local ready=false
    local joining=false
    local function apply(page:any,snapshot:boolean):boolean
        if not valid() or type(page)~="table" or page.base~=cursor or not positive(page.generation)
            or (generation and page.generation~=generation) or type(page.items)~="string"
            or (page.more~="0" and page.more~="1") then return false end
        local rows=if page.items=="" then {} else page.items:split(",")
        if #rows>32 or (page.more=="1" and #rows~=32) then return false end
        local changed:{[string]:Item|boolean}={}
        local after=cursor
        for _,row in rows do
            local parts=row:split(":")
            local key,def,v,s=parts[1],parts[2],parts[3],parts[4]
            if #parts~=4 or not id(key) then return false end
            if def=="" and v=="0" and s=="0" then changed[key]=false
            elseif id(def) and positive(v) and positive(s) then
                changed[key]=table.freeze({instanceId=key,definitionId=def,version=v,serial=s})
            else return false end
            after=nextCursor(after)
        end
        if snapshot then
            if page.cursor~="0" and not positive(page.cursor) then return false end
            if generation and cursor~=page.cursor then return false end
            after=page.cursor
        elseif after~=page.cursor then return false end
        for key,item in changed do
            if not item or not items[key] or items[key].version~=item.version then leases[key]=nil end
            items[key]=item or nil
        end
        generation,cursor=page.generation,after
        return true
    end
    local function fetch(first:boolean):boolean
        local last=""
        repeat
            local fields:Fields={cursor=cursor}
            if first and last~="" then fields.after=last end
            local reply=call(if not first then "sync" elseif last=="" then "join" else "page",fields)
            if reply.status~="ok" or not apply(reply.data,first) then return false end
            if reply.data.more=="0" then
                if not first or last=="" then return true end
                -- Catch changes made between snapshot pages before exposing items.
                first=false
            elseif first then
                local tail=reply.data.items:match("([^,]+)$"):match("^([^:]+)")
                if not id(tail) or tail==last then return false end
                last=tail
            end
        until not valid()
        return false
    end
    local function join(pending:{string},saved:{string})
        if joining or generation or not valid() then return nil end
        joining=true
        local receipts={}
        for _,op in pending do receipts[op]=recover(op) end
        if not fetch(true) then
            generation,cursor=nil,"0"
            table.clear(items)
            joining=false
            return nil
        end
        ready=true
        local refs={}
        for _,key in saved do if items[key] then table.insert(refs,key) end end
        return {references=refs,receipts=receipts}
    end
    local function usable(key:string):boolean
        local l=leases[key]
        return ready and valid() and l~=nil and items[key]~=nil and clock()<l.untilTime
    end
    local function change(key:string,verb:string):boolean
        local item,old=items[key],leases[key]
        local start=clock()
        if not ready or not valid() or not item or busy[key] then return false end
        if verb=="equip" then
            if usable(key) then return false end
        elseif not old or (verb=="renew" and not usable(key)) then return false end
        busy[key]=true
        -- Unequip locally before yielding. A lost release waits for safe expiry.
        if verb=="release" then leases[key]=nil end
        local fields:Fields={instanceId=key}
        if verb=="equip" then fields.expectedVersion=item.version else fields.leaseId=old.id end
        local reply=call(verb,fields)
        busy[key]=nil
        local data=reply.data
        if not valid() or reply.status~="ok" or not data then
            if reply.code=="RESTRICTED" and old then old.untilTime=0 end
            return false
        end
        if verb=="release" then return data.released==old.id end
        if not items[key] or items[key].version~=item.version or data.instanceId~=key
            or data.generation~=generation or data.seconds~="30" or not id(data.leaseId)
            or (verb=="renew" and (data.leaseId~=old.id or leases[key]~=old or clock()>=old.untilTime))
            or clock()>=start+25 then return false end
        leases[key]={id=data.leaseId,untilTime=start+25}
        return true
    end
    -- Invoke from the server's periodic maintenance task, never on the use path.
    local function maintain()
        local renewed=0
        for key,l in table.clone(leases) do
            if leases[key]==l and usable(key) and l.untilTime-clock()<=10 and change(key,"renew") then
                renewed+=1
            end
        end
        return renewed
    end
    return table.freeze({
        maintain=maintain,
        join=join,
        sync=function() return ready and valid() and fetch(false) end,
        list=function() return if ready and valid() then table.clone(items) else {} end,
        equip=function(key:string) return change(key,"equip") end,
        renew=function(key:string) return change(key,"renew") end,
        release=function(key:string) return change(key,"release") end,
        use=usable,
        reward=function(key:string,op:string)
            if not usable(key) or not id(op) then return {status="error",code="NO_LEASE"} end
            local current=leases[key]
            local result=call("reward",{instanceId=key,leaseId=current.id,operationId=op})
            if result.code=="RESTRICTED" and leases[key]==current then current.untilTime=0 end
            return result
        end,
    })
end
return Inventory
