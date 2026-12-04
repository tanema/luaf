-- New lib WIP because I don't think my _ENV works right
local assert = require("test.assert")
local util = require("test.util")
local verbose = _G["verbose"]
local suites = {}
local testResults = {
  pass = {},
  fail = {},
  skip = {},
  error = {},
}

local dotCh = { pass = ".", fail = "F", skip = "S", error = "E" }
local function printf(msg, ...) print(string.format(msg, ...)) end
local function fmtDuration(t)
  assert(type(t) == "number", string.format("bad argument #1 to fmtDuration (number expected, got %s)", type(t)))
  local unit = "s"
  if t < 1 then
    unit, t = "ms", t * 1000
  end
  return string.format("%.2f %s", t, unit)
end

local output = {
  beginSuite = function(suite)
    if verbose then printf("== Suite: %s", suite.name) end
  end,
  preTest = function(name)
    if verbose then printf("  RUN\t%s", name) end
  end,
  postTest = function(_, res)
    if verbose then
      printf(
        "  %s\t%s\t(%s)\t%s",
        string.upper(res.type),
        name,
        fmtDuration(res.elapsed),
        res.msg and tostring(res.msg) or ""
      )
    else
      io.write(dotCh[res.type])
    end
  end,
  done = function(results)
    local ps, fs, ss, es =
      util.tableCount(results.pass),
      util.tableCount(results.fail),
      util.tableCount(results.skip),
      util.tableCount(results.error)
    printf("\nFinished in %s with %d assertions", fmtDuration(results.elapsed), (_G["__LUA_TEST_ASSERTION_TOTAL"] or 0))
    printf("%d passed, %d failed, %d error(s), %d skipped.", ps, fs, es, ss)

    if util.tableCount(results.fail) > 0 then
      print("\nFailures: ")
      for test, res in pairs(results.fail) do
        print("-> " .. test)
        print(res.msg)
        print()
      end
    end

    if util.tableCount(results.error) > 0 then
      print("\nErrors: \n")
      for test, res in pairs(results.error) do
        print("-> " .. test)
        print(res.msg)
        print()
      end
    end

    if util.tableCount(results.skip) > 0 then
      print("\nSkipped:")
      for test, result in pairs(results.skip) do
        print("-> " .. test .. ": " .. result.msg)
      end
    end
  end,
}

local function callHooks(hooks, ...)
  for _, hook in ipairs(hooks) do
    if hook and type(hook) == "function" then hook(...) end
  end
end

local function runSuite(suite)
  output.beginSuite(suite)
  callHooks(suite.setupHooks)
  for name, testFn in pairs(suite.tests) do
    output.preTest(name)
    callHooks(suite.beforeEachHooks, name)
    local startTime = os.clock()
    local ok, result = pcall(testFn)
    local elapsed = os.clock() - startTime
    local isTestResult = type(result) == "table" and result.type
    if ok then
      result = { type = "pass" }
    elseif not ok and not isTestResult then
      result = { type = "error", msg = tostring(result) }
    end
    result.elapsed = elapsed
    testResults[result.type][suite.name .. "." .. name] = result
    callHooks(suite.afterEachHooks, name, result)
    output.postTest(name, result)
  end
  callHooks(suite.teardownHooks)
end

function describe(title, suiteFn, opts)
  assert(type(title) == "string", string.format("bad argument #1 to describe (string expected, got %s)", type(title)))
  assert(
    type(suiteFn) == "function",
    string.format("bad argument #2 to describe (function expected, got %s)", type(suiteFn))
  )

  local options = opts or {}
  local parentDesc = describe
  local testSuite = {
    title = title,
    parent = options.parent,
    setupHooks = {},
    teardownHooks = {},
    beforeEachHooks = {},
    afterEachHooks = {},
    tests = {},
  }

  _ENV.assert = assert
  _ENV.setup = function(hookFn) table.insert(testSuite.setupHooks, hookFn) end
  _ENV.teardown = function(hookFn) table.insert(testSuite.teardownHooks, hookFn) end
  _ENV.beforeEach = function(hookFn) table.insert(testSuite.beforeEachHooks, hookFn) end
  _ENV.afterEach = function(hookFn) table.insert(testSuite.afterEachHooks, hookFn) end
  _ENV.describe = function(suite_title, fn) parentDesc(suite_title, fn, { parent = testSuite }) end

  _ENV.it = function(desc, testFn)
    assert(type(desc) == "string", string.format("bad argument #1 to it (string expected, got %s)", type(desc)))
    assert(type(testFn) == "function", string.format("bad argument #2 to it (function expected, got %s)", type(testFn)))
    testSuite.tests[desc] = testFn
  end

  suiteFn()

  table.insert(suites, testSuite)
end

local testLib = {}

function testLib.run()
  math.randomseed(os.time())
  testResults.startTime = os.clock()
  for _, suite in ipairs(suites) do
    runSuite(suite)
  end
  testResults.elapsed = os.clock() - testResults.startTime
  output.done(testResults)
  if util.tableCount(testResults.error) + util.tableCount(testResults.fail) > 0 then os.exit(1) end
end

return testLib
