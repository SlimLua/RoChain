-- The same session interface is used by the offline Studio preview.
return function(client,actor,decode)
    assert(client.open(actor):await().status=="ok")
    local bag=assert(client.inventory(actor))
    assert(bag.join({},{}))
    local function page(view,cursor,filter)
        local r=client.market(actor,"page","read",{view=view,cursor=cursor or "0",filter=filter or "all"}):await()
        assert(r.status=="ok")
        return decode(r.data.rows),r.data.asOf
    end
    return {
        load=function(cursor,filter)
            assert(bag.sync())
            local balance=client.balance(actor):await()
            assert(balance.status=="ok")
            local offers,stamp=page("browse",cursor,filter)
            local activity=page("activity")
            local inventory={}
            for _,item in bag.list() do
                table.insert(inventory,{item=item.instanceId,definition=item.definitionId,serial=item.serial,version=item.version})
            end
            return {offers=offers,activity=activity,inventory=inventory,balance=balance.data.available,stamp=stamp}
        end,
        history=function(id) return page("history","0",id) end,
        quote=function(_,id) return page("quote","0",id)[1] end,
        submit=function(op,verb,terms)
            return client.market(actor,verb,op,terms):await()
        end,
        recover=function(op) return client.recover(actor,op):await() end,
        close=function() client.forget(actor) end,
    }
end
