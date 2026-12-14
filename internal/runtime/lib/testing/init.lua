local ansi = require("term.ansi")
local dotCh = {
  pass = ".",
  fail = "F",
  skip = "S",
  error = "E",
}

local function plain(str) return tostring(str) end
local plainPalette = setmetatable({}, { __index = function() return plain end })

local function printf(msg, ...) print(string.format(msg, ...)) end

local function tableCount(tbl)
  local count = 0
  for _ in pairs(tbl) do
    count = count + 1
  end
  return count
end

local function fmtDuration(t)
  assert(type(t) == "number", string.format("bad argument #1 to fmtDuration (number expected, got %s)", type(t)))
  local unit = "s"
  if t < 1 then
    unit, t = "ms", t * 1000
  end
  return string.format("%.2f %s", t, unit)
end

local function hooks(opts)
  local c = opts.color and ansi or plainPalette
  local typeColor = { pass = c.green, fail = c.red, skip = c.yellow, error = c.magenta }
  local function count(n, kind, label) return (n > 0 and typeColor[kind] or plain)(n .. label) end
  local out = {}

  out.postTest = function(_, res) io.write(typeColor[res.type](dotCh[res.type])) end

  out.done = function(r, elapsed)
    local ps, fs, ss, es = tableCount(r.pass), tableCount(r.fail), tableCount(r.skip), tableCount(r.error)
    printf("\nFinished in %s with %d assertions", fmtDuration(elapsed), (_G["__LUA_TEST_ASSERTION_TOTAL"] or 0))
    printf(
      "%s, %s, %s, %s.",
      count(ps, "pass", " passed"),
      count(fs, "fail", " failed"),
      count(es, "error", " error(s)"),
      count(ss, "skip", " skipped")
    )

    if fs > 0 then
      print("\n" .. c.bright(c.red("Failures: ")))
      for test, res in pairs(r.fail) do
        print(c.red("-> " .. test))
        print(res.msg)
        print()
      end
    end

    if es > 0 then
      print("\n" .. c.bright(c.magenta("Errors: ")) .. "\n")
      for test, res in pairs(r.error) do
        print(c.magenta("-> " .. test))
        print(res.msg)
        print()
      end
    end

    if ss > 0 then
      print("\n" .. c.bright(c.yellow("Skipped:")))
      for test, result in pairs(r.skip) do
        print(c.yellow("-> " .. test) .. ": " .. result.msg)
      end
    end
  end

  if opts.verbose then
    out.beginSuite = function(suite) printf("== Suite: %s", c.bright(suite.name)) end
    out.preTest = function(name) printf("  %s\t%s", c.cyan("RUN"), name) end
    out.postTest = function(name, res)
      printf(
        "  %s\t%s\t(%s)\t%s",
        typeColor[res.type](string.upper(res.type)),
        name,
        c.dim(fmtDuration(res.elapsed)),
        res.msg and tostring(res.msg) or ""
      )
    end
  end

  return out
end

assert = setmetatable(require("testing.assert"), {
  __call = function(_, ...)
    if select("#", ...) < 1 then error("bad argument #1 to 'assert' (value expected)", 2) end
    if not (...) then
      if select("#", ...) >= 2 then error((select(2, ...)), 2) end
      error("assertion failed!", 2)
    end
    return ...
  end,
})

local root = { children = {} }
local stack = { root }
local running = false
local results = { pass = {}, fail = {}, skip = {}, error = {} }

local function currentNode(fnName)
  if running then error(fnName .. " cannot be called while tests are running", 3) end
  if #stack == 1 and fnName ~= "describe" then error(fnName .. " must be called inside a describe block", 3) end
  return stack[#stack]
end

local function addChild(fnName, name, fn, child, fnOptional)
  if type(name) ~= "string" then
    error(string.format("bad argument #1 to %s (string expected, got %s)", fnName, type(name)), 3)
  elseif type(fn) ~= "function" and not (fnOptional and fn == nil) then
    error(string.format("bad argument #2 to %s (function expected, got %s)", fnName, type(fn)), 3)
  end
  local parent = currentNode(fnName)
  for _, sibling in ipairs(parent.children) do
    if sibling.name == name then error(string.format("duplicate %s name %q", fnName, name), 3) end
  end
  child.name, child.parent = name, parent
  table.insert(parent.children, child)
  return child
end

function describe(name, fn)
  local node = addChild("describe", name, fn, {
    children = {},
    setup = {},
    teardown = {},
    beforeEach = {},
    afterEach = {},
  })
  table.insert(stack, node)
  local ok, err = pcall(fn)
  table.remove(stack)
  if not ok then error(err, 0) end
end

function it(name, fn) addChild("it", name, fn, { fn = fn, pending = fn == nil }, true) end

function fail(msg) error({ type = "fail", msg = msg }) end

function pending(name)
  if not running then return addChild("pending", name, nil, { pending = true }, true) end
  if name ~= nil and type(name) ~= "string" then
    error(string.format("bad argument #1 to pending (string expected, got %s)", type(name)), 2)
  end
  error({ type = "skip", msg = name and "pending: " .. name or "pending" })
end

local function hookAdder(kind)
  return function(fn)
    if type(fn) ~= "function" then
      error(string.format("bad argument #1 to %s (function expected, got %s)", kind, type(fn)), 2)
    end
    table.insert(currentNode(kind)[kind], fn)
  end
end

setup = hookAdder("setup")
teardown = hookAdder("teardown")
beforeEach = hookAdder("beforeEach")
afterEach = hookAdder("afterEach")

local function callAll(fns, ...)
  for _, fn in ipairs(fns) do
    fn(...)
  end
end

local function toResult(ok, err)
  if ok then
    return { type = "pass" }
  elseif type(err) == "table" and err.type then
    return err
  end
  return { type = "error", msg = tostring(err) }
end

local function record(out, name, res, elapsed)
  res.elapsed = elapsed
  results[res.type][name] = res
  out.postTest(name, res)
end

local lastSuitePath
local function runTest(out, node, test, name, suitePath)
  if out.beginSuite and suitePath ~= lastSuitePath then out.beginSuite({ name = suitePath }) end
  lastSuitePath = suitePath
  if out.preTest then out.preTest(name) end
  if test.pending then return record(out, name, { type = "skip", msg = "pending" }, 0) end
  local chain = {}
  while node.parent do
    table.insert(chain, 1, node)
    node = node.parent
  end
  local start = os.clock()
  local ok, err = pcall(function()
    for _, n in ipairs(chain) do
      callAll(n.beforeEach, test.name)
    end
    test.fn()
  end)
  local afterOk, afterErr = pcall(function()
    for i = #chain, 1, -1 do
      callAll(chain[i].afterEach, test.name)
    end
  end)
  if ok and not afterOk then
    ok, err = afterOk, afterErr
  end
  record(out, name, toResult(ok, err), os.clock() - start)
end

local function runNode(out, node, path)
  local ok, err = pcall(callAll, node.setup)
  if not ok then return record(out, path .. " (setup)", toResult(ok, err), 0) end
  for _, child in ipairs(node.children) do
    local childPath = path .. " " .. child.name
    if child.children then
      runNode(out, child, childPath)
    else
      runTest(out, node, child, childPath, path)
    end
  end
  ok, err = pcall(callAll, node.teardown)
  if not ok then record(out, path .. " (teardown)", toResult(ok, err), 0) end
end

local function run(opts)
  if #root.children == 0 then return true end
  local out = hooks(opts or {})
  running = true
  _G["__LUA_TEST_ASSERTION_TOTAL"] = 0
  local start = os.clock()
  for _, node in ipairs(root.children) do
    runNode(out, node, node.name)
  end
  out.done(results, os.clock() - start)
  return tableCount(results.fail) + tableCount(results.error) == 0
end

return {
  run = run,
  hooks = hooks,
}
