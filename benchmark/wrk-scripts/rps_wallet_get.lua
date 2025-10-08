wrk.method = "GET"
wrk.headers["Content-Type"] = "application/json"

local walletId = "a8a32603-c793-4c5f-9028-dcbf72287a58"

function request()
    local path = "/api/v1/wallets/" .. walletId
    return wrk.format(nil, path)
end

function response(status, headers, body)
    if status ~= 200 then
        print("Error: " .. status .. " - " .. body)
    end
end