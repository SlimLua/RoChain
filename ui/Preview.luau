-- Disposable counterparties. No game data, secrets or network.
return function()
    local offers,activity,inventory,done={},{},{},{}
    local balance=1250
    local function offer(name,serial,price,mine)
        return {definition=name,item=name..serial,serial=tostring(serial),price=tostring(price),mine=mine,
            order="lot"..serial,side="exact",supply="250",version="1",trait="v1",policy="1_1_",bps="0",expiry=tostring(os.time()+3600)}
    end
    offers={offer("Sky Shard",184,1000,"false"),offer("Tide Pearl",72,240,"false"),offer("Sunstone",16,650,"false")}
    inventory={offer("Frost Opal",42,300,"true")}
    return {
        load=function(_,filter)
            local rows={}
            for _,o in offers do if filter=="all" or o.definition:lower():find(filter:lower(),1,true) then table.insert(rows,o) end end
            return {offers=rows,activity=activity,inventory=inventory,balance=tostring(balance),stamp=tostring(os.time()),demo=true}
        end,
        quote=function()return {policy="1_1_",bps="0",minimum="2",maximum="9999"} end,
        history=function()return {} end,
        submit=function(op,verb,t)
            if done[op] then return done[op] end
            task.wait(0.4)
            local source=if verb=="place" then inventory else offers
            for i,o in source do
                if o.item==t.item or (t.order and o.order==t.order) then
                    if verb=="buy" and balance<tonumber(o.price) then return {status="rejected",code="INSUFFICIENT_FUNDS"} end
                    table.remove(source,i)
                    if verb=="place" then
                        o.price=t.price
                        o.order=op
                        table.insert(offers,o)
                    else
                        o.mine="true"
                        if verb=="buy" then balance-=tonumber(o.price) end
                        table.insert(inventory,o)
                    end
                    table.insert(activity,1,{direction=verb,item=o.definition.." #"..o.serial,price=o.price})
                    done[op]={status="committed"}
                    return done[op]
                end
            end
            return {status="rejected",code="STALE_TERMS"}
        end,
        recover=function(op)return done[op] or {status="pending"} end,
        close=function()end,
    }
end
