--!strict
-- The scheduler owns all physical calls for this server credential, including retries.
local Queue = {}

export type Result = {
    status: "ok" | "committed" | "rejected" | "pending" | "error",
    code: string?,
    data: {[string]: string}?,
}
export type Handle = {
    operationId: string?,
    poll: (self: Handle) -> Result?,
    await: (self: Handle) -> Result,
}
export type Options = {
    concurrency: number?,
    capacity: number?,
    timeout: number?,
    attempts: number?,
    backoff: number?,
    callsPerMinute: number?,
}
export type Attempt = (number) -> (Result, boolean, number?)
type Job = {
    key: string, intent: string, priority: number, write: boolean,
    handle: Handle, finish: (Result) -> (), deadline: number,
    attempts: number, uncertain: boolean, sent: boolean, run: Attempt,
}

local function option(value: number?, default: number, low: number, high: number, integer: boolean?): number
    local n = value or default
    assert(n >= low and n <= high and (not integer or n % 1 == 0), "invalid queue setting")
    return n
end

function Queue.new(options: Options, runtime: any)
    local task, clock, random = runtime.task, runtime.clock, runtime.random
    local concurrency = option(options.concurrency, 4, 1, 16, true)
    local capacity = option(options.capacity, 64, concurrency, 512, true)
    local timeout = option(options.timeout, 6, 0.01, 60)
    local attempts = option(options.attempts, 3, 1, 5, true)
    local backoff = option(options.backoff, 0.2, 0.001, 5)
    local budget = option(options.callsPerMinute, 100, 1, 500, true)
    local stats = {
        calls = 0, retries = 0, coalesced = 0, duplicates = 0, throttled = 0,
        timeouts = 0, malformed = 0, dropped = 0, pending = 0, active = 0, peak = 0,
    }
    local jobs: {[string]: Job} = {}
    local ready: {Job} = {}
    local starts: {number} = {}

    local function promise(operationId: string?): (Handle, (Result) -> ())
        local value: Result? = nil
        local waiters: {thread} = {}
        local handle: Handle = {
            operationId = operationId,
            poll = function() return value end,
            await = function()
                if value then return value end
                table.insert(waiters, coroutine.running())
                return coroutine.yield()
            end,
        }
        local function resolve(result: Result)
            if value then return end
            if result.data then table.freeze(result.data) end
            value = table.freeze(result)
            for _, waiter in waiters do
                if coroutine.status(waiter) == "suspended" then task.defer(waiter, value) end
            end
            table.clear(waiters)
        end
        return table.freeze(handle), resolve
    end

    local function immediate(code: string, op: string?): Handle
        local handle, resolve = promise(op)
        resolve({status = "error", code = code})
        return handle
    end

    local function finish(job: Job, result: Result)
        if jobs[job.key] ~= job then return end
        jobs[job.key] = nil
        stats.pending -= 1
        local pos = table.find(ready, job)
        if pos then table.remove(ready, pos) end
        if job.write and job.uncertain and result.status ~= "committed" and result.status ~= "rejected" then
            result = {status = "pending", code = "UNKNOWN_OUTCOME"}
        end
        job.finish(result)
    end

    local function expire(job: Job)
        if jobs[job.key] ~= job then return end
        stats.timeouts += 1
        if job.sent then job.uncertain = true end
        finish(job, {status = "error", code = "DEADLINE"})
    end

    local pump: () -> ()
    local function enqueue(job: Job)
        if jobs[job.key] ~= job then return end
        -- Stable FIFO inside each priority. Retries yield their slot during backoff.
        local at = #ready + 1
        while at > 1 and ready[at - 1].priority > job.priority do at -= 1 end
        table.insert(ready, at, job)
        task.defer(pump)
    end

    local function dispatch(job: Job)
        local ok, result, retry, retryAfter = pcall(job.run,job.deadline)
        stats.active -= 1
        job.sent = false
        task.defer(pump)
        if jobs[job.key] ~= job then return end
        if clock() >= job.deadline then
            job.uncertain = true
            expire(job)
            return
        end
        if not ok then
            result, retry, retryAfter = {status = "error", code = "TRANSPORT"}, true, nil
        end
        if result.code == "MALFORMED" then stats.malformed += 1 end
        if result.code == "RATE_LIMITED" then stats.throttled += 1 end
        if retry and result.code ~= "RATE_LIMITED" then job.uncertain = true end
        if retry and job.attempts < attempts then
            local delay = math.max(retryAfter or 0, backoff * 2^(job.attempts-1) * (0.5 + random()*0.5))
            if clock()+delay < job.deadline then
                task.delay(delay, enqueue, job)
                return
            end
        end
        finish(job, result)
    end

    pump = function()
        while stats.active < concurrency and #ready > 0 do
            local job = table.remove(ready, 1) :: Job
            local now = clock()
            while starts[1] and now-starts[1] >= 60 do table.remove(starts, 1) end
            if now >= job.deadline then
                expire(job)
            elseif #starts >= budget then
                stats.dropped += 1
                finish(job, {status = "error", code = "LOCAL_BUDGET"})
            else
                table.insert(starts, now)
                job.attempts += 1
                job.sent = true
                if job.attempts > 1 then stats.retries += 1 end
                stats.calls += 1
                stats.active += 1
                stats.peak = math.max(stats.peak, stats.active)
                task.spawn(dispatch, job)
            end
        end
    end

    local function submit(key: string, intent: string, priority: number, write: boolean, op: string?, run: Attempt): Handle
        local existing = jobs[key]
        if existing then
            if existing.intent ~= intent then return immediate("INTENT_CONFLICT", op) end
            if write then stats.duplicates += 1 else stats.coalesced += 1 end
            return existing.handle
        end
        if stats.pending >= capacity then
            stats.dropped += 1
            return immediate("QUEUE_FULL", op)
        end
        local handle, resolve = promise(op)
        local job: Job = {
            key = key, intent = intent, priority = priority, write = write,
            handle = handle, finish = resolve, deadline = clock()+timeout, attempts = 0,
            uncertain = false, sent = false, run = run,
        }
        jobs[key] = job
        stats.pending += 1
        task.delay(timeout, expire, job)
        enqueue(job)
        return handle
    end
    return {submit = submit, immediate = immediate, metrics = function() return table.clone(stats) end}
end

return Queue
