--!strict
local Core = if script then require(script.Parent.Core) else require("./Core")
local Mock = {}

-- A transport double. Records safe request shapes only, never session headers.
function Mock.new(respond:(Core.Request,number)->(number,any,number?))
    local calls:{{path:string,method:string}}={}
    return {
        calls=calls,
        send=function(req:Core.Request)
            table.insert(calls,{path=req.path,method=req.method})
            return respond(req,#calls)
        end,
    }
end
return Mock
