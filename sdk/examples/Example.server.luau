--!strict
-- Disposable demonstration only. Uses a fake hold and no network or credentials.
local Players=game:GetService("Players")
local HttpService=game:GetService("HttpService")
local RoChain=require(game:GetService("ServerScriptService").RoChain)
local client=RoChain.mock(function(req)
    if req.path=="sessions" then
        return 201,{session=string.rep("x",43)},nil
    end
    local op=req.path:match("^coins/reserve/([%w_%-]+)$")
    assert(op and req.body)
    return 200,{
        status="committed",transactionId="example_"..op,operationId=op,
        currency="COIN",amount=req.body.amount,holdId=op,
    },nil
end)
local buttons=RoChain.Boundary.new(client,os.clock)

local function joined(player:Player)
    local actor=tostring(player.UserId)
    if client.open(actor):await().status~="ok" or player.Parent~=Players then return end
    -- Real integration must derive the operation from durable server state.
    local ticket=HttpService:GenerateGUID(false)
    if buttons.offer(actor,ticket,"example_"..ticket,"800") then
        player:SetAttribute("RoChainExampleTicket",ticket)
    end
end
local remote=Instance.new("RemoteFunction")
remote.Name="RoChainExample"
remote.OnServerInvoke=function(player:Player,payload:any)
    local handle=buttons.confirm(tostring(player.UserId),payload)
    if not handle then return "denied" end
    return handle:await().status
end
remote.Parent=game:GetService("ReplicatedStorage")
Players.PlayerRemoving:Connect(function(player) buttons.forget(tostring(player.UserId)) end)
Players.PlayerAdded:Connect(joined)
for _,player in Players:GetPlayers() do task.spawn(joined,player) end
