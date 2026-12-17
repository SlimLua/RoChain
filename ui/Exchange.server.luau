local http=game:GetService("HttpService")
local players=game:GetService("Players")
local preview=require(script.Parent.Preview)
local gateway=require(script.Parent.Gateway)
-- Only a trusted host may supply a configured player client.
local client=nil
assert(client or game:GetService("RunService"):IsStudio(),"Preview is Studio-only")
local sessions={}
local remote=Instance.new("RemoteFunction")
remote.Name="Exchange"
local function guid() return http:GenerateGUID(false) end
local function process(p,s,verb,arg,extra)
    if not s.api then
        s.api=if client then gateway(client,tostring(p.UserId),function(v)return http:JSONDecode(v)end) else preview()
    end
    if verb=="load" then
        if s.pending then
            local r=s.api.recover(s.pending)
            if r.status~="committed" and r.status~="rejected" then return {status="pending"} end
            s.pending=nil
        end
        local cursor=if arg=="next" then s.nextCursor else "0"
        if not cursor then return {status="end"} end
        local filter=if extra and extra:match("^[%w_%-]+$") then extra else "all"
        local state=s.api.load(cursor,filter)
        s.nextCursor=if #state.offers==10 then state.offers[10].cursor else nil
        s.snapshot=state
        s.ticket=nil
        s.offline=false
        state.more=s.nextCursor~=nil
        return state
    end
    if not s.snapshot or s.offline or s.pending then return {status="read only"} end
    if verb=="confirm" then
        local t=s.ticket
        if not t or t.id~=arg or os.clock()>=t.untilTime then return {status="expired"} end
        s.ticket=nil
        s.pending=t.id
        local result=s.api.submit(t.id,t.verb,t.terms)
        if result.status=="committed" or result.status=="rejected" then s.pending=nil end
        return {status=result.status,code=result.code}
    end
    local terms,action,fee,price,history
    if verb=="list" then
        for _,item in s.snapshot.inventory do
            if item.item~=arg then continue end
            if not extra or not extra:match("^[1-9]%d?%d?%d?$") then break end
            local q=s.api.quote(item.definition,item.item)
            if not q or tonumber(extra)<tonumber(q.minimum) or tonumber(extra)>tonumber(q.maximum) then break end
            action,price="place",extra
            terms={item=arg,definition=item.definition,trait=q.trait or item.trait or "v1",version=item.version,
                side="exact",quantity="1",price=price,policy=q.policy,ttl="3600"}
            fee=math.floor(tonumber(price)*tonumber(q.bps)/10000)
        end
    elseif verb=="select" then
        for _,o in s.snapshot.offers do
            if o.order~=arg or o.side~="exact" then continue end
            price=o.price
            action=if o.mine=="true" then "cancel" else "buy"
            terms=if action=="buy" then {order=o.order,item=o.item,policy=o.policy,price=o.price} else {order=o.order}
            fee=math.floor(tonumber(price)*tonumber(o.bps)/10000)
            history=s.api.history(o.item)
        end
    end
    if not action then return {status="Unavailable or invalid price"} end
    local id=guid()
    s.ticket={id=id,verb=action,terms=terms,untilTime=os.clock()+30}
    return {ticket=id,action=action,price=price,fee=fee,history=history}
end
remote.OnServerInvoke=function(p,verb,arg,extra)
    for _,v in {verb,arg,extra} do if type(v)~="string" or #v>64 then return {status="denied"} end end
    local s=sessions[p] or {}
    sessions[p]=s
    if s.busy then return {status="pending"} end
    s.busy=true
    local ok,result=pcall(process,p,s,verb,arg,extra)
    s.busy=false
    if not ok then s.offline=true;return {status="read only"} end
    return result
end
players.PlayerRemoving:Connect(function(p)
    local s=sessions[p]
    if s and s.api then s.api.close() end
    sessions[p]=nil
end)
remote.Parent=game:GetService("ReplicatedStorage")
