local t = require("internal.runtime.lib.test")
local constructTests = {}

function constructTests.testIfStatElimination()
  local a = 0
  if false then
    a = 3 // 0
    a = 0 % 0
  end
  t.assert.Eq(a, 0)
end

function constructTests.testMathPriorities()
  t.assert.Eq(2 ^ 3 ^ 2, 2 ^ (3 ^ 2))
  t.assert.Eq(2 ^ 3 * 4, (2 ^ 3) * 4)
  t.assert.Eq(2.0 ^ -2, 1 / 4)
  t.assert.Eq(-2 ^ -(-2), -(-(-4)))
  t.assert.True(not nil and 2 and not (2 > 3 or 3 < 2))
  t.assert.Eq(-3 - 1 - 5, 0 + 0 - 9)
  t.assert.Eq(-2 ^ 2, -4)
  t.assert.Eq((-2) ^ 2, 4)
  t.assert.Eq(2 * 2 - 3 - 1, 0)
  t.assert.Eq(-3 % 5, 2)
  t.assert.Eq(-3 + 5, 2)
  t.assert.Eq(2 * 1 + 3 / 3, 3)
  t.assert.Eq(1 + 2 .. 3 * 1, "33")
  t.assert.True(not (2 + 1 > 3 * 1))
  t.assert.Greater("a" .. "b", "a")
  t.assert.Eq(0xF0 | 0xCC ~ 0xAA & 0xFD, 0xF4)
  t.assert.Eq(0xFD & 0xAA ~ 0xCC | 0xF0, 0xF4)
  t.assert.Eq(0xF0 & 0x0F + 1, 0x10)
  t.assert.Eq(3 ^ 4 // 2 ^ 3 // 5, 2)
  t.assert.Eq(-3 + 4 * 5 // 2 ^ 3 ^ 2 // 9 + 4 % 10 / 3, -3 + (((4 * 5) // (2 ^ (3 ^ 2))) // 9) + ((4 % 10) / 3))
  t.assert.True(not ((true or false) and nil))
  t.assert.True(true or false and nil)
  t.assert.True((((1 or false) and true) or false) == true)
  t.assert.True((((nil and true) or false) and true) == false)
  t.assert.Eq(-(1 or 2), -1)
  t.assert.Eq((1 and 2) + (-1.25 or -4), 0.75)
  t.assert.Eq((nil or 1) + 1, 2)
  t.assert.Eq((10 or 1) + 1, 11)
  t.assert.True((2 < 3) or 1)
  t.assert.Eq(2 < 3 and 4, 4)
  t.assert.True((1 > 2) and 1 or 2 == 2)
  t.assert.True((2 > 1) and 2 or 1 == 2)
  t.assert.Eq(1234567890, tonumber("1234567890"))
  t.assert.Eq(1234567890 + 1, 1234567891)
end

function constructTests.testOperators()
  local operand = { 3, 100, 5.0, -10, -5.0, 10000, -10000 }
  local operator = { "+", "-", "*", "/", "//", "%", "^", "&", "|", "^", "<<", ">>", "==", "~=", "<", ">", "<=", ">=" }
  for _, op in ipairs(operator) do
    local f = load(string.format("return function (x,y) return x %s y end", op))()
    for _, o1 in ipairs(operand) do
      for _, o2 in ipairs(operand) do
        local gab = f(o1, o2)

        _ENV.XX = o1
        t.assert.Eq(load(string.format("return XX %s %s", op, o2))(), gab)

        _ENV.XX = o2
        t.assert.Eq(load(string.format("return (%s) %s XX", o1, op))(), gab)

        t.assert.Eq(load(string.format("return (%s) %s %s", o1, op, o2))(), gab)
      end
    end
  end
  _ENV.XX = nil
end

function constructTests.testConstOperandOrder()
  local x = 3
  t.assert.Eq(7, 10 - x)
  t.assert.Eq(10 / 3, 10 / x)
  t.assert.Eq(3, 10 // x)
  t.assert.Eq(1, 10 % x)
  t.assert.Eq(8.0, 2 ^ x)
  t.assert.Eq(-7, x - 10)
  t.assert.Eq(0.3, x / 10)
  t.assert.Eq(0, x // 10)
  t.assert.Eq(3, x % 10)
  t.assert.Eq(9.0, x ^ 2)
  t.assert.Eq(13, 10 + x)
  t.assert.Eq(130, 127 + x + 0)
  t.assert.Eq(-125, x + -128)
  t.assert.Eq(131, x + 128)
  t.assert.Eq(2, 6 & x)
  t.assert.Eq(7, 6 | x)
  t.assert.Eq(5, 6 ~ x)
end

function constructTests.testConstOperandMetamethodOrder()
  local function order(a, b) return type(a) .. "," .. type(b) end
  local obj = setmetatable({}, {
    __add = order,
    __sub = order,
    __mul = order,
    __div = order,
    __mod = order,
    __pow = order,
    __idiv = order,
    __band = order,
    __bor = order,
    __bxor = order,
    __concat = order,
  })
  t.assert.Eq("number,table", 1 + obj)
  t.assert.Eq("number,table", 1 - obj)
  t.assert.Eq("number,table", 1 * obj)
  t.assert.Eq("number,table", 1 / obj)
  t.assert.Eq("number,table", 1 % obj)
  t.assert.Eq("number,table", 1 ^ obj)
  t.assert.Eq("number,table", 1 // obj)
  t.assert.Eq("number,table", 1 & obj)
  t.assert.Eq("number,table", 1 | obj)
  t.assert.Eq("number,table", 1 ~ obj)
  t.assert.Eq("table,number", obj + 1)
  t.assert.Eq("table,number", obj - 1)
  t.assert.Eq("table,number", obj * 1)
  t.assert.Eq("table,number", obj / 1)
  t.assert.Eq("table,number", obj % 1)
  t.assert.Eq("table,number", obj ^ 1)
  t.assert.Eq("table,number", obj // 1)
  t.assert.Eq("table,number", obj & 1)
  t.assert.Eq("table,number", obj | 1)
  t.assert.Eq("table,number", obj ~ 1)
  t.assert.Eq("number,table", 1 .. obj)
  t.assert.Eq("table,number", obj .. 1)
end

function constructTests.testSwappedConstOperands()
  local function order(a, b) return type(a) .. ":" .. tostring(b) end
  local obj = setmetatable({}, { __add = order, __mul = order })
  local one <const> = 1
  t.assert.Eq("number:" .. tostring(obj), 300 + obj)
  t.assert.Eq("number:" .. tostring(obj), 2.5 * obj)
  t.assert.Eq("number:" .. tostring(obj), one + obj)
  t.assert.Eq("string:" .. tostring(obj), "5" + obj)
  local x = 3
  t.assert.Eq(4, 1 + x)
  t.assert.Eq(303, 300 + x)
  t.assert.Eq(7.5, 2.5 * x)
  t.assert.Eq(4, one + x)
  t.assert.Eq(math.mininteger, 1 + math.maxinteger)
  t.assert.Eq(3, 1 + "2")
  t.assert.Eq(6, 2 * "3")
  t.assert.Eq(-2, 1 - x)
end

function constructTests.testSignedZeroConstants()
  local x = 1
  local z = -0.0
  t.assert.Eq(-math.huge, 1 / z)
  t.assert.Eq(math.huge, 1 / (x * 0.0))
  t.assert.Eq(-math.huge, 1 / (x * -0.0))
  t.assert.Eq(math.huge, 1 / (x * 0.0))
  t.assert.Eq("float", math.type(2.0))
  t.assert.Eq(-3, -3.0)
end

function constructTests.testSwappedBitwiseConstOperands()
  local function order(a, b) return math.type(a) or type(a), math.type(b) or type(b) end
  local obj = setmetatable({}, { __band = order, __bor = order, __bxor = order, __shl = order, __shr = order })
  t.assert.Eq("integer", 3 & obj)
  t.assert.Eq("integer", 3 | obj)
  t.assert.Eq("integer", 3 ~ obj)
  t.assert.Eq("integer", 1 << obj)
  t.assert.Eq("integer", 1 >> obj)
  t.assert.Eq("table", obj & 3)
  t.assert.Eq("table", obj << 1)
  local x, f = 5, 2.0
  t.assert.Eq(1, 3 & x)
  t.assert.Eq(7, 3 | x)
  t.assert.Eq(6, 3 ~ x)
  t.assert.Eq(32, 1 << x)
  t.assert.Eq(-32, -1 << x)
  t.assert.Eq(0, 1 >> x)
  t.assert.Eq(4, 1 << f)
  t.assert.Eq(2, 3 & f)
  t.assert.Eq(0, 1 << (x + 59))
  t.assert.Eq(0, 1 << (x * 13))
  t.assert.Error(function() return 1 << 1.5 + x end, "number has no integer representation")
end

function constructTests.testCompareMetamethodOrder()
  local seen
  local obj = setmetatable({}, {
    __lt = function(a, b)
      seen = type(a) .. "," .. type(b)
      return true
    end,
  })
  local _ = 1 < obj
  t.assert.Eq("number,table", seen)
  _ = obj < 1
  t.assert.Eq("table,number", seen)
end

function constructTests.testGreaterThanMetamethodOrder()
  local seen
  local function record(name)
    return function(a, b)
      seen = name .. ":" .. type(a) .. "," .. type(b)
      return true
    end
  end
  local obj = setmetatable({}, { __lt = record("lt"), __le = record("le") })
  local other = setmetatable({}, { __lt = record("lt"), __le = record("le") })
  t.assert.True(obj > 1)
  t.assert.Eq("lt:number,table", seen)
  t.assert.True(1 > obj)
  t.assert.Eq("lt:table,number", seen)
  t.assert.True(obj >= 1)
  t.assert.Eq("le:number,table", seen)
  t.assert.True(1 >= obj)
  t.assert.Eq("le:table,number", seen)
  t.assert.True(obj > 1000)
  t.assert.Eq("lt:number,table", seen)
  local first
  local mt = {
    __lt = function(a)
      first = a
      return true
    end,
  }
  local left, right = setmetatable({}, mt), setmetatable({}, mt)
  local _ = left > right
  t.assert.Eq(right, first)
  _ = obj >= other
  t.assert.Eq("le:table,table", seen)
end

function constructTests.testFloatDivisionByZero()
  local zero, one, minusOne = 0, 1, -1
  local folded = 0 / 0
  local runtime = zero / zero
  t.assert.True(folded ~= folded)
  t.assert.True(runtime ~= runtime)
  t.assert.Eq(math.huge, 1 / 0)
  t.assert.Eq(-math.huge, -1 / 0)
  t.assert.Eq(math.huge, one / zero)
  t.assert.Eq(-math.huge, minusOne / zero)
  t.assert.Eq(-math.huge, one / -0.0)
  t.assert.Eq(math.huge, 1 // 0.0)
  t.assert.Eq(-math.huge, -1 // 0.0)
  local mod = 5 % 0.0
  t.assert.True(mod ~= mod)
end

function constructTests.testNonFiniteToString()
  local zero = 0
  t.assert.Eq("inf", tostring(1 / 0))
  t.assert.Eq("-inf", tostring(-1 / 0))
  t.assert.Eq("inf", tostring(math.huge))
  t.assert.Eq("inf", 1 / 0 .. "")
  t.assert.Eq("x-inf", "x" .. -1 / 0)
  t.assert.Eq("x-inf", "x" .. -1 / zero)
  local nan = tostring(zero / zero)
  t.assert.True(nan == "nan" or nan == "-nan")
  t.assert.Eq("a1.5", "a" .. 1.5)
  t.assert.Eq(math.huge, load("return " .. string.format("%q", 1 / 0))())
  t.assert.Eq(-math.huge, load("return " .. string.format("%q", -1 / 0))())
  local reloaded = load("return " .. string.format("%q", 0 / 0))()
  t.assert.True(reloaded ~= reloaded)
end

function constructTests.testMathHuge()
  t.assert.Eq("float", math.type(math.huge))
  t.assert.Eq(math.huge, math.huge * 2)
  t.assert.True(math.huge > 1e308)
  t.assert.True(math.huge > math.maxinteger)
  t.assert.True(-math.huge < math.mininteger)
  local diff = math.huge - math.huge
  t.assert.True(diff ~= diff)
  t.assert.Eq(5.5, 5.5 % math.huge)
end

function constructTests.testCompareNaN()
  local nan = math.sqrt(-1)
  t.assert.False(nan < 1)
  t.assert.False(nan <= 1)
  t.assert.False(nan > 1)
  t.assert.False(nan >= 1)
  t.assert.False(1 < nan)
  t.assert.False(1 <= nan)
  t.assert.False(1 > nan)
  t.assert.False(1 >= nan)
  t.assert.False(nan <= nan)
  t.assert.False(nan == nan)
  t.assert.True(nan ~= nan)
  local one = 1
  t.assert.False(one <= nan)
  t.assert.False(nan >= one)
  t.assert.False(math.maxinteger <= nan)
  t.assert.False(nan <= math.mininteger)
  local hit = false
  if nan <= 1 or nan >= 1 then hit = true end
  t.assert.False(hit)
end

function constructTests.testCompareIntegerPrecision()
  local m = math.maxinteger
  t.assert.False(m == m - 1)
  t.assert.True(m ~= m - 1)
  t.assert.True(m - 1 < m)
  t.assert.False(m <= m - 1)
  t.assert.True(m > m - 1)
  t.assert.False(m - 1 >= m)

  local exact = math.tointeger(2 ^ 53)
  local f = 2 ^ 53
  t.assert.False(exact + 1 == f)
  t.assert.True(exact + 1 > f)
  t.assert.True(f < exact + 1)
  t.assert.False(exact + 1 <= f)
  t.assert.True(exact == f)
  t.assert.False(m + 0.0 == m)
  t.assert.True(m < m + 0.0)
  t.assert.True(math.mininteger == -2 ^ 63)
  t.assert.True(math.mininteger <= -2 ^ 63)
  t.assert.False(9007199254740993 == 9007199254740992)
  t.assert.True(9007199254740993 > 9007199254740992)
  t.assert.False(9007199254740993 == 2 ^ 53)
end

function constructTests.testGreaterThanOrder()
  local log = {}
  local function f(n)
    log[#log + 1] = n
    return n
  end
  t.assert.False(f(1) > f(2))
  t.assert.False(f(3) >= f(4))
  t.assert.Eq("1,2,3,4", table.concat(log, ","))
  local a = 5
  t.assert.True(a > 3)
  t.assert.True(a >= 5)
  t.assert.False(a > 5)
  t.assert.True(3 < a)
  t.assert.False(3 > a)
  t.assert.False(-1 >= a)
  t.assert.True(a > -128)
  t.assert.False(127 < a)
  t.assert.True(a > 4.5)
  local hits = 0
  if a > 3 then hits = hits + 1 end
  if a >= 6 then hits = hits + 100 end
  if not (a > 5) then hits = hits + 1 end
  if 10 > a and a >= -5 then hits = hits + 1 end
  t.assert.Eq(3, hits)
end

function constructTests.testStringCoercionOperandOrder()
  local s = "3"
  t.assert.Eq(7, 10 - s)
  t.assert.Eq(-7, s - 10)
  t.assert.Eq(2.0, 6 / s)
  t.assert.Eq(0.5, s / 6)
end

function constructTests.testAddImmediateFloat()
  local f = 1.5
  t.assert.Eq(2.5, f + 1)
  t.assert.Eq(-126.5, f + -128)
end

function constructTests.testCompareImmediateNonZeroRegister()
  local x = 1
  local a, b, c, d = 0, x < 3, x <= 1, x == 1
  t.assert.Eq(0, a)
  t.assert.True(b)
  t.assert.True(c)
  t.assert.True(d)
  local e, f, g = x < 1, x <= 0, x == 2
  t.assert.False(e)
  t.assert.False(f)
  t.assert.False(g)
  local s = "a"
  local h, i = s == "a", s == "b"
  t.assert.True(h)
  t.assert.False(i)
end

function constructTests.testCompareImmediateNegative()
  local x = -5
  t.assert.True(x < -1)
  t.assert.False(x < -5)
  t.assert.True(x <= -5)
  t.assert.False(x <= -6)
  t.assert.True(x == -5)
  t.assert.False(x == -1)
  t.assert.True(x < 127)
  t.assert.False(x < -128)
end

function constructTests.testShortCircuitLocals()
  local yes, no, none, other = "y", false, nil, "o"
  local a, b, c, d = 0, yes and other, no and other, none and other
  t.assert.Eq(0, a)
  t.assert.Eq("o", b)
  t.assert.Eq(false, c)
  t.assert.Eq(nil, d)
  local e, f, g = yes or other, no or other, none or no
  t.assert.Eq("y", e)
  t.assert.Eq("o", f)
  t.assert.Eq(false, g)
  t.assert.Eq("o", no or none or other)
  t.assert.Eq(false, yes and no and other)
  yes = yes and other
  t.assert.Eq("o", yes)
end

function constructTests.testConditionJumps()
  local function pick(a, b)
    if a and b then
      return "and"
    elseif a or b then
      return "or"
    elseif not a and not b then
      return "neither"
    end
    return "unreachable"
  end
  t.assert.Eq("and", pick(1, 2))
  t.assert.Eq("or", pick(nil, 2))
  t.assert.Eq("or", pick(1, false))
  t.assert.Eq("neither", pick(nil, false))

  local nan = 0 / 0
  local hit = false
  if not (nan < 1) then hit = true end
  t.assert.True(hit)

  local s = "x"
  local count = 0
  if s ~= "y" then count = count + 1 end
  if s == "x" then count = count + 1 end
  if s ~= "x" then count = count + 100 end
  if -3 < -1 and not (-1 < -3) then count = count + 1 end
  t.assert.Eq(3, count)

  local i, total = 0, 0
  while i < 10 and total < 20 do
    i = i + 1
    total = total + i
  end
  t.assert.Eq(6, i)
  t.assert.Eq(21, total)

  i = 0
  repeat
    i = i + 1
  until i >= 5 or i == -1
  t.assert.Eq(5, i)
end

function constructTests.testCompareImmediateFloat()
  local x = 1.5
  t.assert.True(x < 2)
  t.assert.False(x <= 1)
  t.assert.False(x == 1)
  t.assert.True(x == 1.5)
end

function constructTests.testConstOperandErrors()
  local x = 1.5
  t.assert.Error(function() return {} & 1 end, "attempt to perform bitwise operation on a table value")
  t.assert.Error(function() return {} - 1 end, "attempt to perform arithmetic on a table value")
  t.assert.Error(function() return x | 1 end, "has no integer representation")
end

function constructTests.testSillyLoops()
  -- should not hang or do anything silly
  repeat
  until 1
  repeat
  until true
  while false do
  end
  while nil do
  end
  for i = 1, 1000 do
    break
  end
end

function constructTests.testFirstNameNotAnUpValue()
  local a
  local function f(x)
    x = { a = 1 }
    x = { x = 1 }
    x = { G = 1 }
  end
end

function constructTests.testTableWithMoreThan256Const()
  local code = { "local x = {" }
  for i = 1, 257 do
    code[#code + 1] = i .. ".1,"
  end
  code[#code + 1] = "};"
  local tblSrc = table.concat(code)
  t.assert.Eq(load(tblSrc .. "return (1 ~ (2 or 3))")(), 1 ~ 2)
  t.assert.Eq(load(tblSrc .. "return (1 | (2 or 3))")(), 1 | 2)
  t.assert.Eq(load(tblSrc .. "return (1 + (2 or 3))")(), 1 + 2)
  t.assert.Eq(load(tblSrc .. "return (1 << (2 or 3))")(), 1 << 2)
end

function constructTests.testReturnValuesInTables()
  local function f(i)
    if type(i) ~= "number" then return i, "jojo" end
    if i > 0 then return i, f(i - 1) end
  end

  local x = { f(3), f(5), f(10) }
  t.assert.Eq(x[1], 3)
  t.assert.Eq(x[2], 5)
  t.assert.Eq(x[3], 10)
  t.assert.Eq(x[4], 9)
  t.assert.Eq(x[12], 1)
  t.assert.Nil(x[nil])

  x = { f("alo"), f("xixi"), nil }
  t.assert.Eq(x[1], "alo")
  t.assert.Eq(x[2], "xixi")
  t.assert.Nil(x[3])

  x = { f("alo") .. "xixi" }
  t.assert.Eq(x[1], "aloxixi")

  x = { f({}) }
  t.assert.Eq(x[2], "jojo")
  t.assert.IsTable(x[1])
end

function constructTests.testFnCall()
  local f = function(i)
    if i < 10 then
      return "a"
    elseif i < 20 then
      return "b"
    elseif i < 30 then
      return "c"
    end
  end

  t.assert.Eq(f(3), "a")
  t.assert.Eq(f(12), "b")
  t.assert.Eq(f(26), "c")
  t.assert.Nil(f(100))
end

function constructTests.testGettingFunkyWithLoopVariables()
  local n, i, tbl, a = 100, 3, {}, nil
  while not a do
    a = 0
    for i = 1, n do
      for i = i, 1, -1 do
        a = a + 1
        tbl[i] = 1
      end
    end
  end
  t.assert.Eq(a, n * (n + 1) / 2)
  t.assert.Eq(i, 3)
  t.assert.NotNil(tbl[1])
  t.assert.NotNil(tbl[n])
  t.assert.Nil(tbl[0])
  t.assert.Nil(tbl[n + 1])
end

function constructTests.testRepeatLoops()
  local function fn(b)
    local x = 1
    repeat
      local a
      if b == 1 then
        local b = 1
        x = 10
        break
      elseif b == 2 then
        x = 20
        break
      elseif b == 3 then
        x = 30
      else
        local a, b, c, d = math.sin(1)
        x = x + 1
      end
    until x >= 12
    return x
  end
  t.assert.Eq(fn(1), 10)
  t.assert.Eq(fn(2), 20)
  t.assert.Eq(fn(3), 30)
  t.assert.Eq(fn(4), 12)
end

function constructTests.testIfStat()
  local fn = function(i)
    if i < 10 then
      return "a"
    elseif i < 20 then
      return "b"
    elseif i < 30 then
      return "c"
    else
      return 8
    end
  end
  t.assert.Eq(fn(3), "a")
  t.assert.Eq(fn(12), "b")
  t.assert.Eq(fn(26), "c")
  t.assert.Eq(fn(100), 8)
  t.assert.Eq(fn(100) * 2 + 3 or nil, 19)
end

function constructTests.testWhileLoops()
  local function f(i)
    while 1 do
      if i > 0 then
        i = i - 1
      else
        return
      end
    end
  end

  local function g(i)
    while 1 do
      if i > 0 then
        i = i - 1
      else
        return
      end
    end
  end

  f(10)
  g(10)
end

function constructTests.testContinueOutsideLoop() t.assert.SyntaxError("continue", "use of a continue outside of loop") end

function constructTests.testBreakInFunctionInsideLoop()
  t.assert.SyntaxError("while true do local f = function() break end end", "use of a break outside of loop")
  t.assert.SyntaxError("for i = 1, 2 do local function f() continue end end", "use of a continue outside of loop")
end

function constructTests.testLabelAtEndOfNestedFunction()
  local function outer()
    local a = 1
    do
      local function inner()
        goto e
        local b = 2
        ::e::
      end
      inner()
    end
    return a
  end
  t.assert.Eq(1, outer())
end

function constructTests.testReturnValues()
  function f() return 1, 2, 3 end

  local a, b, c = f()
  t.assert.Eq(a, 1)
  t.assert.Eq(b, 2)
  t.assert.Eq(c, 3)

  a, b, c = (f())
  t.assert.Eq(a, 1)
  t.assert.Nil(b)
  t.assert.Nil(c)

  a, b = 3 and f()
  t.assert.Eq(a, 1)
  t.assert.Nil(b)

  local function g()
    f()
    return
  end

  t.assert.Nil(g())
  local function fg() return nil or f() end

  a, b = fg()
  t.assert.Eq(a, 1)
  t.assert.Nil(b)
end

function constructTests.testConstants()
  local prog <const> = [[local x <XXX> = 10]]
  t.assert.SyntaxError(prog, "unknown attribute 'XXX'")
  t.assert.SyntaxError([[local xxx <const> = 20; xxx = 10]], "attempt to assign to const variable 'xxx'")
  t.assert.SyntaxError(
    [[
    local xx;
    local xxx <const> = 20;
    local yyy;
    local function foo ()
      local abc = xx + yyy + xxx;
      return function () return function () xxx = yyy end end
    end
  ]],
    "attempt to assign to const variable 'xxx'"
  )
  t.assert.SyntaxError(
    [[
    local x <close> = nil
    x = io.open()
  ]],
    "attempt to assign to const variable 'x'"
  )
end

function constructTests.testShortCircuit()
  _ENV.GLOB1 = math.random(0, 1)
  local basiccases = {
    { "nil", nil },
    { "false", false },
    { "true", true },
    { "10", 10 },
    { "(0==_ENV.GLOB1)", 0 == _ENV.GLOB1 },
  }

  local prog
  if _ENV.GLOB1 == 0 then
    basiccases[2][1] = "F" -- constant false

    prog = [[
    local F <const> = false
    if %s then IX = true end
    return %s
]]
  else
    basiccases[4][1] = "k10" -- constant 10

    prog = [[
    local k10 <const> = 10
    if %s then IX = true end
    return %s
  ]]
  end

  local binops <const> = {
    {
      " and ",
      function(a, b)
        if not a then
          return a
        else
          return b
        end
      end,
    },
    {
      " or ",
      function(a, b)
        if a then
          return a
        else
          return b
        end
      end,
    },
  }

  local cases <const> = {}
  local function createcases(n)
    local res = {}
    for i = 1, n - 1 do
      for _, v1 in ipairs(cases[i]) do
        for _, v2 in ipairs(cases[n - i]) do
          for _, op in ipairs(binops) do
            local tbl = {
              "(" .. v1[1] .. op[1] .. v2[1] .. ")",
              op[2](v1[2], v2[2]),
            }
            res[#res + 1] = tbl
            res[#res + 1] = { "not" .. tbl[1], not tbl[2] }
          end
        end
      end
    end
    return res
  end

  cases[1] = basiccases
  for i = 2, 3 do
    cases[i] = createcases(i)
  end

  local i = 0
  for n = 1, 3 do
    for _, v in pairs(cases[n]) do
      local s = v[1]
      local p = load(string.format(prog, s, s), "")
      IX = false
      t.assert.Eq(p(), v[2])
      t.assert.Eq(IX, not not v[2])
      i = i + 1
    end
  end

  IX = nil
  _ENV.GLOB1 = nil
end

function constructTests.testSyntaxErrors()
  t.assert.SyntaxError("for x do", "malformed for statement")
  t.assert.SyntaxError("x:call", "expected")
end

return constructTests
