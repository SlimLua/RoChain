--!strict
local Core = if script then require(script.Parent.Core) else require("./Core")
local Http = {}
export type Config = {
    origin:string,
    economy:string,
    secretName:string,
    role:Core.Role,
}

local function id(s:string):boolean
    return type(s)=="string" and #s>=1 and #s<=64 and s:match("^[%w_%-]+$")~=nil
end

-- Only trusted construction code supplies the origin and Roblox service.
function Http.new(config:Config,service:any,universe:string,server:string):Core.Transport
    assert(config.origin:match("^https://[%w%.%-]+$") and #config.origin<=255,"HTTPS hostname required")
    assert(id(config.economy) and id(server) and universe:match("^[1-9]%d*$"),"invalid binding")
    assert(id(config.secretName),"invalid secret name")
    local auth=service:GetSecret(config.secretName):AddPrefix("Bearer ")
    local root=config.origin.."/v1/economies/"..config.economy.."/"
    return function(request:Core.Request)
        local headers:any={
            Authorization=auth,
            ["X-RoChain-Environment"]="development",
            ["X-RoChain-Universe"]=universe,
            ["X-RoChain-Server"]=server,
        }
        if request.session then headers["X-RoChain-Session"]=request.session end
        local options:any={Url=root..request.path,Method=request.method,Headers=headers}
        if request.body then
            options.Body=service:JSONEncode(request.body)
            assert(#options.Body<=1024,"request too large")
            headers["Content-Type"]="application/json"
        end
        local reply=service:RequestAsync(options)
        local retryAfter=nil
        for name,value in reply.Headers or {} do
            if string.lower(name)=="retry-after" then retryAfter=tonumber(value) end
        end
        local raw=nil
        if reply.StatusCode>=200 and reply.StatusCode<300 and type(reply.Body)=="string" and #reply.Body<=8192 then
            local ok,decoded=pcall(service.JSONDecode,service,reply.Body)
            if ok then raw=decoded end
        end
        return reply.StatusCode,raw,retryAfter
    end
end
return Http
