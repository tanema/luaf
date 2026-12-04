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

return closeTests
