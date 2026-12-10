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

function mathLibTests.testFloorCeilReturnIntegers()
  t.assert.Eq("integer", math.type(math.floor(2.5)))
  t.assert.Eq(2, math.floor(2.5))
  t.assert.Eq("integer", math.type(math.ceil(2.5)))
  t.assert.Eq(3, math.ceil(2.5))
  t.assert.Eq(-3, math.floor(-2.5))
  t.assert.Eq("integer", math.type(math.floor(-0.0)))
  t.assert.Eq(math.maxinteger, math.floor(math.maxinteger))
  t.assert.Eq(math.mininteger, math.ceil(math.mininteger))
  t.assert.Eq("float", math.type(math.floor(1e100)))
  t.assert.Eq("float", math.type(math.floor(2 ^ 63)))
  t.assert.Eq("float", math.type(math.ceil(math.huge)))
  t.assert.True(math.floor(0 / 0) ~= math.floor(0 / 0))
end

function mathLibTests.testAbs()
  t.assert.Eq(2, math.abs(-2))
  t.assert.Eq("integer", math.type(math.abs(-2)))
  t.assert.Eq(2, math.abs(2))
  t.assert.Eq(2.5, math.abs(-2.5))
  t.assert.Eq("float", math.type(math.abs(-2.5)))
  t.assert.Eq(math.mininteger, math.abs(math.mininteger))
  t.assert.Eq(math.maxinteger, math.abs(-math.maxinteger))
  t.assert.Eq(math.huge, math.abs(-math.huge))
  t.assert.Eq(2.0, math.abs("-2"))
  t.assert.Eq("float", math.type(math.abs("-2")))
  t.assert.Eq("float", math.type(math.abs("2")))
end

function mathLibTests.testFmodTypes()
  t.assert.Eq(1, math.fmod(7, 2))
  t.assert.Eq("integer", math.type(math.fmod(7, 2)))
  t.assert.Eq(-1, math.fmod(-7, 2))
  t.assert.Eq("float", math.type(math.fmod("7", 2)))
  t.assert.Eq(1.5, math.fmod(7.5, 2))
  t.assert.Eq(0, math.fmod(math.mininteger, -1))
  t.assert.Error(function() math.fmod(1, 0) end, "zero")
end

function mathLibTests.testModfTypes()
  local ip, frac = math.modf(3)
  t.assert.Eq("integer", math.type(ip))
  t.assert.Eq(0.0, frac)
  t.assert.Eq("float", math.type(frac))
  t.assert.Eq(math.maxinteger, (math.modf(math.maxinteger)))
  ip, frac = math.modf("3")
  t.assert.Eq("float", math.type(ip))
  t.assert.Eq({ 3.0, 0.5 }, { math.modf(3.5) })
  t.assert.Eq({ -3.0, -0.5 }, { math.modf(-3.5) })
  t.assert.Eq({ math.huge, 0.0 }, { math.modf(math.huge) })
end

function mathLibTests.testToInteger()
  t.assert.Eq(3, math.tointeger(3))
  t.assert.Eq(3, math.tointeger(3.0))
  t.assert.Eq("integer", math.type(math.tointeger(3.0)))
  t.assert.Eq(3, math.tointeger("3"))
  t.assert.Eq(3, math.tointeger("3.0"))
  t.assert.Nil(math.tointeger(3.5))
  t.assert.Nil(math.tointeger("abc"))
  t.assert.Nil(math.tointeger({}))
  t.assert.Nil(math.tointeger(2 ^ 63))
  t.assert.Eq(2 ^ 53, math.tointeger(2 ^ 53))
  t.assert.Error(function() math.tointeger() end, "value expected")
end

return mathLibTests
