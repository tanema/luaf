describe("main", function()
  it("assignment", function()
    local a, b, c, d, e = 1, 2, 3, 4, 5
    -- ensure b can use a, and the final value is discarded
    local function varargReturn(x, y, ...) return ... end

    local x, y, z = varargReturn(a, b, c, d, e)
    assert.Eq(3, x, "x equals")
    assert.Eq(4, y, "y equals")
    assert.Eq(5, z, "z equals")
  end)

  it("concat", function() assert.Eq("23value", (23 .. "value"), "Concat failed to output proper value") end)

  it("goto", function()
    local gotoSum = 0
    goto test1
    ::test2::
    gotoSum = gotoSum + 1
    goto test3
    ::test1::
    gotoSum = gotoSum + 1
    goto test2
    gotoSum = gotoSum + 44
    ::test3::
    assert.Eq(2, gotoSum, "goto sum!")
  end)

  it("if stmt", function()
    if false then
      fail("bad if statement")
    elseif true then
      assert.True(true)
    else
      fail("bad if statement")
    end

    if false then
      fail("bad if statement")
    elseif false then
      fail("bad if statement")
    else
      assert.True(true, "assert if statment")
    end
  end)

  it("tables", function()
    local testTable = { 1, 2, 3, foo = "bar", 22 }
    assert.Eq("bar", testTable.foo, "table key index")
    assert.Eq("bar", testTable["foo"], "table key index")
    assert.Eq(1, testTable[1], "table index 1 ")
    assert.Eq(2, testTable[2], "table index 2")
    assert.Eq(3, testTable[3], "table index 3")
    assert.Eq(22, testTable[4], "table index 4")
  end)

  it("fn calls", function()
    local function testNoReturn() end

    local function testOneReturn() return 22 end

    local function test2Return() return 33, 44 end

    assert.Nil(testNoReturn(), "function call, no return")
    assert.Eq(22, testOneReturn(), "function call one return")
    local ret1, ret2 = test2Return()
    assert.Eq(33, ret1, "function call 2 return")
    assert.Eq(44, ret2, "function call 2 return")

    local msg = "hello inside a function"
    local function testUpval() return msg end
    assert.Eq(msg, testUpval(), "upvalue return!")
  end)

  it("repeat loop", function()
    local repeatSum = 0
    repeat
      repeatSum = repeatSum + 1
    until repeatSum >= 10
    assert.Eq(10, repeatSum, "repeat stat")
  end)

  it("while loop", function()
    local whileSum = 0
    while whileSum < 10 do
      whileSum = whileSum + 1
    end
    assert.Eq(10, whileSum, "while loop")
  end)

  it("for num loop", function()
    local forNumSum = 0
    for i = 10, 1, -1 do
      forNumSum = forNumSum + i
    end
    assert.Eq(55, forNumSum, "for num" .. forNumSum)
  end)

  it("ipairs", function()
    local tbl = { 93, 22, 78, 22 }
    for key, val in ipairs(tbl) do
      assert.Eq(val, tbl[key], "for in loop")
    end
  end)

  it("pairs", function()
    local tbl2 = { a = 12, b = 54, c = 99 }
    local valSums = 0
    for key, val in pairs(tbl2) do
      assert.True(key == "a" or key == "b" or key == "c")
      valSums = valSums + val
    end
    assert.Eq(165, valSums, "forlist val" .. valSums)
  end)

  it("select", function()
    local function test() return 1, 2, 3, 4 end

    local s1, s2, s3 = select(-3, test())
    assert.Eq(2, s1, "select1")
    assert.Eq(3, s2, "select3")
    assert.Eq(4, s3, "select4")
  end)

  it("change fn args", function()
    local obj = { count = 0 }
    local function add(arg) arg.count = arg.count + 1 end
    add(obj)
    assert.Eq(1, obj.count, "function call should have changed param")
  end)

  it("tail call", function()
    local function fib(n, a, b)
      if n == 0 then
        return a
      elseif n == 1 then
        return b
      end
      return fib(n - 1, b, a + b)
    end
    fib(35, 0, 1)
  end)

  it("logic", function()
    assert.Eq(2, 10 and 2)
    assert.Eq(10, 10 or 2)
    assert.Eq(10, 10 or false)
    assert.True(not (nil and nil))
    assert.Eq("alo", nil or "alo")
    assert.Nil(nil and 10)
    assert.False(false and 10)
    assert.True(true or 10)
    assert.Eq(10, false or 10)
    assert.NotEq(false, nil)
    assert.NotEq(nil, false)
    assert.True(not nil)
    assert.False(not not nil)
    assert.True(not not 1)
    assert.True(not not (6 or nil))
    assert.False(not not (nil and 56))
    assert.False(not not (nil and true))
    assert.False(not 10)
    assert.False(not {})
    assert.False(not 0.5)
    assert.False(not "x")
    assert.True({} ~= {})
  end)

  it("multipl return values", function()
    local a = {}
    local b
    local function f() return 10, 11, 12 end
    a.x, b, a[1] = 1, 2, f()
    assert.Eq(1, a.x)
    assert.Eq(2, b)
    assert.Eq(10, a[1])

    a[f()], b, a[f() + 3] = f(), a, "x"
    assert.Eq(10, a[10])
    assert.Eq(b, a)
    assert.Eq("x", a[13])

    local fillTable = function(n)
      local x = {}
      for i = 1, n do
        x[i] = i
      end
      return table.unpack(x)
    end

    local a, b, c
    a, b = 0, fillTable(1)
    assert.Eq(0, a)
    assert.Eq(1, b)

    a, b, c = 0, 5, fillTable(4)
    assert.Eq(0, a)
    assert.Eq(5, b)
    assert.Eq(1, c)

    a, b, c = 0, 5, fillTable(0)
    assert.Eq(0, a)
    assert.Eq(5, b)
    assert.Nil(c)
  end)

  it("table bool vals", function()
    local a = {}
    a[true] = 20
    a[false] = 10
    assert.Eq(20, a[1 < 2])
    assert.Eq(10, a[1 > 2])
  end)

  it("conflict with mult assign", function()
    local a, i, j, b
    a = { "a", "b" }
    i = 1
    j = 2
    b = a
    i, a[i], a, j, a[j], a[i + j] = j, i, i, b, j, i
    assert.Eq(2, i)
    assert.Eq(1, b[1])
    assert.Eq(1, a)
    assert.Eq(j, b)
    assert.Eq(2, b[2])
    assert.Eq(1, b[3])
    a = {}
    local function foo() -- assigining to upvalues
      b, a.x, a = a, 10, 20
    end
    foo()
    assert.Eq(20, a)
    assert.Eq(10, b.x)
  end)

  it("conflicts with upval", function()
    local a, i, j, b
    a = { "a", "b" }
    i = 1
    j = 2
    b = a
    local function foo()
      i, a[i], a, j, a[j], a[i + j] = j, i, i, b, j, i
    end
    foo()
    assert.Eq(2, i)
    assert.Eq(1, b[1])
    assert.Eq(1, a)
    assert.Eq(j, b)
    assert.Eq(b[2], 2)
    assert.Eq(1, b[3])
    local tbl = {}
    (function(a)
      tbl[a], a = 10, 20
    end)(1)
    assert.Eq(10, tbl[1])
  end)

  it("upval calls", function()
    local function foo()
      local a
      return function()
        local b
        a, b = 3, 14 -- local and upvalue have same index
        return a, b
      end
    end

    local a, b = foo()()
    assert.Eq(3, a)
    assert.Eq(14, b)
  end)

  it("long name fn", function()
    local a = {}
    a.aVeryLongName012345678901234567890123456789012345678901234567890123456789 = 10
    local function foo() return a.aVeryLongName012345678901234567890123456789012345678901234567890123456789 end
    assert.Eq(10, foo())
    assert.Eq(10, a.aVeryLongName012345678901234567890123456789012345678901234567890123456789)
  end)

  it("type", function()
    assert.Eq("boolean", type(1 < 2))
    assert.Eq("boolean", type(true))
    assert.Eq("boolean", type(false))
    assert.Eq("nil", type(nil))
    assert.Eq("number", type(-3))
    assert.Eq("string", type("x"))
    assert.Eq("table", type({}))
    assert.Eq("function", type(type))
    assert.Eq(type(pcall), type(print))
    local function f(x) end
    assert.Eq(type(f), "function")
  end)
end)
