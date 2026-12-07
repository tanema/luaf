local t = require("internal.runtime.lib.test")
local closeTests = {}

function closeTests.testClose()
  local closed = false
  local function test()
    local a <close> = setmetatable({}, {
      __close = function() closed = true end,
    })
  end
  test()
  t.assert.True(closed, "close not called")
end

local function callAll(fns)
  local res = {}
  for i, fn in ipairs(fns) do
    res[i] = fn()
  end
  return res
end

function closeTests.testWhileClosesEachIteration()
  local fns, i = {}, 1
  while i <= 3 do
    local v = i
    fns[#fns + 1] = function() return v end
    i = i + 1
  end
  local _, _, _ = "a", "b", "c"
  t.assert.Eq({ 1, 2, 3 }, callAll(fns))
end

function closeTests.testRepeatClosesEachIteration()
  local fns, i = {}, 1
  repeat
    local v = i
    fns[#fns + 1] = function() return v end
    i = i + 1
  until v >= 3
  local _, _, _ = "a", "b", "c"
  t.assert.Eq({ 1, 2, 3 }, callAll(fns))
end

function closeTests.testBreakClosesUpvalues()
  local fns, i = {}, 1
  while true do
    local v = i
    fns[#fns + 1] = function() return v end
    if i >= 3 then break end
    i = i + 1
  end
  local _, _, _ = "a", "b", "c"
  t.assert.Eq({ 1, 2, 3 }, callAll(fns))
end

function closeTests.testBreakFromNestedLoop()
  local fns = {}
  for i = 1, 2 do
    while true do
      local v = i
      fns[#fns + 1] = function() return v end
      break
    end
  end
  local _, _, _ = "a", "b", "c"
  t.assert.Eq({ 1, 2 }, callAll(fns))
end

function closeTests.testForwardGotoClosesUpvalues()
  local f
  do
    local x = 10
    f = function() return x end
    goto out
  end
  ::out::
  local y = 20
  t.assert.Eq(10, f())
  t.assert.Eq(20, y)
end

local function closer(log, name, raise)
  return setmetatable({}, {
    __close = function(_, err)
      log[#log + 1] = name .. ":" .. tostring(err)
      if raise then error(raise, 0) end
    end,
  })
end

function closeTests.testClosesAtBlockExitInReverseOrder()
  local log = {}
  do
    local a <close> = closer(log, "a")
    local b <close> = closer(log, "b")
    log[#log + 1] = "body"
  end
  log[#log + 1] = "after"
  t.assert.Eq({ "body", "b:nil", "a:nil", "after" }, log)
end

function closeTests.testClosesEachLoopIteration()
  local log = {}
  for i = 1, 3 do
    local v <close> = closer(log, tostring(i))
  end
  t.assert.Eq({ "1:nil", "2:nil", "3:nil" }, log)
end

function closeTests.testClosesOnBreakAndGoto()
  local log = {}
  while true do
    local v <close> = closer(log, "break")
    break
  end
  do
    local v <close> = closer(log, "goto")
    goto out
  end
  ::out::
  t.assert.Eq({ "break:nil", "goto:nil" }, log)
end

function closeTests.testNilAndFalseAreNotClosed()
  local function f()
    local a <close> = nil
    local b <close> = false
    return "ok"
  end
  t.assert.Eq("ok", f())
end

function closeTests.testNonClosableValueErrorsAtDeclaration()
  local reached = false
  local ok, err = pcall(function()
    local x <close> = {}
    reached = true
  end)
  t.assert.False(ok)
  t.assert.Contains(err, "variable 'x' got a non-closable value")
  t.assert.False(reached)
end

function closeTests.testCloseRemovedAfterDeclarationErrors()
  local mt = { __close = function() end }
  local ok, err = pcall(function()
    local x <close> = setmetatable({}, mt)
    mt.__close = nil
  end)
  t.assert.False(ok)
  t.assert.Contains(err, "metamethod 'close'")
end

function closeTests.testReturnValuesSurviveClose()
  local log = {}
  local function f()
    local a <close> = closer(log, "a")
    local x, y = 1, 2
    return x, y, "three"
  end
  t.assert.Eq({ 1, 2, "three" }, { f() })
  t.assert.Eq({ "a:nil" }, log)
end

function closeTests.testReturnCallClosesAfterCall()
  local log = {}
  local function g()
    log[#log + 1] = "g"
    return "g"
  end
  local function f()
    local a <close> = closer(log, "a")
    return g()
  end
  t.assert.Eq("g", f())
  t.assert.Eq({ "g", "a:nil" }, log)
end

function closeTests.testErrorIsPassedToClose()
  local log = {}
  local ok, err = pcall(function()
    local a <close> = closer(log, "a")
    error("boom", 0)
  end)
  t.assert.False(ok)
  t.assert.Eq("boom", err)
  t.assert.Eq({ "a:boom" }, log)
end

function closeTests.testCloseErrorsReplacePendingError()
  local log = {}
  local ok, err = pcall(function()
    local a <close> = closer(log, "a", "from a")
    local b <close> = closer(log, "b", "from b")
    error("boom", 0)
  end)
  t.assert.False(ok)
  t.assert.Eq("from a", err)
  t.assert.Eq({ "b:boom", "a:from b" }, log)
end

function closeTests.testCloseErrorOnNormalExitIsRaised()
  local log = {}
  local ok, err = pcall(function()
    local a <close> = closer(log, "a")
    local b <close> = closer(log, "b", "from b")
    return "unreached"
  end)
  t.assert.False(ok)
  t.assert.Eq("from b", err)
  t.assert.Eq({ "b:nil", "a:from b" }, log)
end

function closeTests.testCloseErrorAtBlockExitIsRaised()
  local log = {}
  local ok, err = pcall(function()
    do
      local a <close> = closer(log, "a", "from a")
    end
    log[#log + 1] = "unreached"
  end)
  t.assert.False(ok)
  t.assert.Eq("from a", err)
  t.assert.Eq({ "a:nil" }, log)
end

return closeTests
