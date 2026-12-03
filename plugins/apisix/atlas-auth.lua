--
-- atlas-auth: APISIX plugin for Atlas (TODO v0.1.13).
--
-- Validates the player token on requests routed to Atlas and injects the
-- player identity into headers Atlas understands. Typical deployment:
-- login service issues tokens → client calls APISIX → this plugin checks
-- the token and forwards X-Atlas-Player-ID to Atlas public endpoints.
--
-- Config:
--   token_header   header carrying the player token (default "X-Player-Token";
--                  "Authorization: Bearer <token>" is also accepted)
--   account_header header injected for Atlas (default "X-Atlas-Player-ID")
--   accounts       map of token → account id (static mapping; point at your
--                  token service for real deployments)
--   required       reject requests without a valid token (default true)
--   strip_token    remove the player token header before proxying (default false)
--   object_auth    optional caller-class guard (default off): the listed
--                  methods never reach the listed URI patterns, regardless
--                  of which account the token maps to. This owns the
--                  object-level authorization boundary for the public port —
--                  directory writes belong to game servers, which reach the
--                  registry port directly and never traverse this gateway.
--     methods      request methods under guard (default POST/PUT/PATCH/DELETE)
--     paths        URI patterns ("*" wildcard) under guard; empty disables
--     reject_code  status returned on violation (default 403)
--
-- Returns 401 when required and the token is missing or unknown, and 403
-- when object_auth blocks the method/URI combination.
--

local core = require("apisix.core")

local plugin_name = "atlas-auth"

local schema = {
    type = "object",
    properties = {
        token_header = { type = "string", default = "X-Player-Token" },
        account_header = { type = "string", default = "X-Atlas-Player-ID" },
        accounts = {
            type = "object",
            additionalProperties = { type = {"string", "number"} },
        },
        required = { type = "boolean", default = true },
        strip_token = { type = "boolean", default = false },
        object_auth = {
            type = "object",
            properties = {
                methods = {
                    type = "array",
                    items = { type = "string" },
                    default = { "POST", "PUT", "PATCH", "DELETE" },
                },
                paths = { type = "array", items = { type = "string" } },
                reject_code = { type = "integer", default = 403 },
            },
        },
    },
    required = {},
}

local _M = {
    version = 0.1,
    priority = 2500,
    name = plugin_name,
    schema = schema,
}

local function bearer_token(headers)
    local authz = headers["authorization"]
    if not authz then
        return nil
    end
    local tok = authz:match("[Bb]earer%s+(.+)")
    return tok
end

-- uri_matches tests uri against a pattern whose trailing (or sole) "*"
-- matches any tail, e.g. "/v1/directory/characters/*".
local function uri_matches(uri, pattern)
    local rx = pattern:gsub("([%p])", function(c)
        if c == "*" then
            return ".*"
        end
        return "%" .. c
    end)
    return uri:match("^" .. rx .. "$") ~= nil
end

function _M.check(conf)
    return true
end

function _M.access(conf, ctx)
    -- Caller-class guard first: it does not depend on token validity —
    -- anything traversing this gateway is a player-side caller, and the
    -- guarded endpoints are not for that class at all.
    local oa = conf.object_auth
    if oa and oa.paths and #oa.paths > 0 then
        local method = core.request.get_method(ctx)
        local methods = (oa.methods and #oa.methods > 0) and oa.methods
            or { "POST", "PUT", "PATCH", "DELETE" }
        local guarded = false
        for _, m in ipairs(methods) do
            if m == method then
                guarded = true
                break
            end
        end
        if guarded then
            local uri = ctx.var and ctx.var.uri or ""
            for _, pat in ipairs(oa.paths) do
                if uri_matches(uri, pat) then
                    core.log.warn("atlas-auth: blocking ", method, " ", uri,
                        " by object_auth (player tokens cannot call this endpoint)")
                    return core.response.exit(oa.reject_code or 403, {
                        message = "endpoint not available through the public gateway",
                    })
                end
            end
        end
    end

    local headers = core.request.headers(ctx)
    -- APISIX lowercases incoming header names; match against the lowered
    -- form so configurations like "X-Player-Token" keep working.
    local token = headers[(conf.token_header or ""):lower()] or bearer_token(headers)

    if not token then
        if conf.required then
            core.log.warn("atlas-auth: missing player token, rejecting")
            return core.response.exit(401, { message = "player token required" })
        end
        return
    end

    local account = conf.accounts and conf.accounts[token]
    if not account then
        if conf.required then
            core.log.warn("atlas-auth: unknown player token, rejecting")
            return core.response.exit(401, { message = "invalid player token" })
        end
        return
    end

    -- Inject the identity Atlas routes on (routing/account lookups).
    core.request.set_header(ctx, conf.account_header, tostring(account))

    if conf.strip_token then
        ngx.req.clear_header(conf.token_header)
    end
end

return _M
