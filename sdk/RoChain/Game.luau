-- The host owns ordinary progress and a separate durable grant journal.
-- put must insert once or compare all terms. finish must be idempotent.
local Game={}
function Game.new(player,issuer,store,actor)
    local bag
    local online=false
    local function reconcile()
        local ok,rows=pcall(store.pending,actor)
        if not ok or not rows then return false end
        for op,terms in rows do
            local r=player.recover(actor,op):await()
            -- Replay the original terms to detect a source-ID collision even
            -- when a receipt already exists for this actor.
            if r.status=="pending" or r.status=="committed" then
                r=issuer.submit(actor,op,"Mint",terms):await()
            end
            if r.status~="committed" or not r.data or r.data.definitionId~=terms.definitionId
                or r.data.definitionVersion~=terms.definitionVersion or not r.data.instanceId then return false end
            local saved,done=pcall(store.finish,actor,op,r.data.instanceId)
            if not saved or not done then return false end
        end
        return true
    end
    local function load(saved)
        online=false
        if player.open(actor):await().status~="ok" or issuer.open(actor):await().status~="ok" then return nil end
        if not reconcile() then return nil end
        bag=player.inventory(actor)
        local state=bag.join({},saved)
        online=state~=nil
        return state
    end
    local function loot(op,terms)
        if not online then return "blocked" end
        online=false
        local ok,written=pcall(store.put,actor,op,table.clone(terms))
        if not ok or not written then return "blocked" end
        online=reconcile() and bag.sync()
        return if online then "committed" else "pending"
    end
    return {
        loot=loot,load=load,reconnect=load,
        equip=function(id) return online and bag.equip(id) end,
        use=function(id) return online and bag.use(id) end,
        release=function(id) return bag and bag.release(id) end,
        maintain=function() return if online then bag.maintain() else 0 end,
        save=function(slots)
            if not online then return nil end
            local items,refs=bag.list(),{}
            for _,id in slots do if items[id] then table.insert(refs,id) end end
            return refs
        end,
        readOnly=function() return not online end,
        disconnect=function() online=false;player.forget(actor);issuer.forget(actor) end,
    }
end
return Game
