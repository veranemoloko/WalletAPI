-- post_single_wallet_high_rps.lua
wrk.method = "POST"
wrk.headers["Content-Type"] = "application/json"

local walletId = "a8a32603-c793-4c5f-9028-dcbf72287a58"
local amount = 100

function request()
    local body = string.format(
        '{"walletId":"%s","operationType":"DEPOSIT","amount":%d}',
        walletId,
        amount
    )
    return wrk.format(nil, "/api/v1/wallet", nil, body)
end
