--!strict
local Core = if script then require(script.Parent.Core) else require("./Core")

-- One server-authored button per player. The client only echoes an opaque
-- ticket. The operation ID, actor, amount and action come from server state.
local Boundary = {}
type Ticket = {token:string, operation:string, amount:string, expires:number, handle:Core.Handle?}
function Boundary.new(client:Core.Client,clock:()->number)
    local tickets:{[string]:Ticket}={}
    local function offer(actor:string,token:string,operation:string,amount:string)
        local existing=tickets[actor]
        if existing and existing.handle then
            local prior=existing.handle:poll()
            if not prior or prior.status=="pending" then return false end
        end
        tickets[actor]={token=token,operation=operation,amount=amount,expires=clock()+30}
        return true
    end
    local function confirm(actor:string,payload:any):Core.Handle?
        if type(payload)~="table" or getmetatable(payload)~=nil then return nil end
        if rawget(payload,"action")~="Confirm" or type(rawget(payload,"ticket"))~="string" then return nil end
        if #payload.ticket>64 then return nil end
        for k in payload do if k~="action" and k~="ticket" then return nil end end
        local t=tickets[actor]
        if not t or payload.ticket~=t.token or clock()>=t.expires or t.handle then return nil end
        t.handle=client.submit(actor,t.operation,"Reserve",{amount=t.amount})
        return t.handle
    end
    return {
        offer=offer, confirm=confirm,
        forget=function(actor:string)
            tickets[actor]=nil
            client.forget(actor)
        end,
    }
end
return Boundary
