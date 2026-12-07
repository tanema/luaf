local t = require("internal.runtime.lib.test")
local mathLibTests = {}

function mathLibTests.testFmod()
  t.assert.Eq(0, math.fmod(4, 2))
  t.assert.Eq("integer", math.type(math.fmod(4, 2)))
  t.assert.Eq(-2, math.fmod(-5, 3))
  t.assert.Eq(2, math.fmod(5, -3))
  t.assert.Eq(1.5, math.fmod(5.5, 2))
  t.assert.Eq("float", math.type(math.fmod(4.0, 2)))
  t.assert.Error(function() math.fmod(1, 0) end, "zero")
  t.assert.True(math.fmod(1, 0.0) ~= math.fmod(1, 0.0)) -- NaN
end

function mathLibTests.testModf()
  t.assert.Eq({ 3, 0.5 }, { math.modf(3.5) })
  t.assert.Eq({ -2, -0.5 }, { math.modf(-2.5) })
end

return mathLibTests
