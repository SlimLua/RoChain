--!strict
local RunService=game:GetService("RunService")
assert(RunService:IsServer() and script:IsDescendantOf(game:GetService("ServerScriptService")),
    "RoChain must run in ServerScriptService")
local Core=require(script.Core)
local Queue=require(script.Queue)
local Http=require(script.Http)
local rng=Random.new()
local runtime={task=task,clock=os.clock,random=function() return rng:NextNumber() end}

export type Result=Core.Result
export type Handle=Core.Handle
export type Client=Core.Client
export type Config=Http.Config

local RoChain={Game=require(script.Game),Boundary=require(script.Boundary)}
function RoChain.new(config:Config,options:Queue.Options?):Client
    local send=Http.new(config,game:GetService("HttpService"),tostring(game.GameId),game.JobId)
    return Core.new(config.role,send,options or {},runtime)
end
function RoChain.mock(send:Core.Transport,options:Queue.Options?):Client
    return Core.new("player",send,options or {},runtime)
end
return table.freeze(RoChain)
