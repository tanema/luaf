describe("errors", function()
  it("error info", function()
    assert.Error(function() error("hi", 0) end, "hi")
    assert.Error(function() error("hi", 0) end, "")
  end)

  it("traceback lines", function()
    local function inner() return debug.traceback(), debug.getinfo(1).currentline end
    local function outer()
      local tb, innerLine = inner()
      return tb, innerLine, debug.getinfo(1).currentline - 1
    end
    local tb, innerLine, outerLine = outer()
    local innerAt = string.find(tb, ":" .. innerLine .. ": in inner", 1, true)
    local outerAt = string.find(tb, ":" .. outerLine .. ": in outer", 1, true)
    assert.NotNil(innerAt, tb)
    assert.NotNil(outerAt, tb)
    assert.Less(innerAt, outerAt, "innermost frame should be listed first")
    assert.Nil(string.find(tb, ":0: in", 1, true))

    local function skipSelf() return debug.traceback("msg", 2) end
    assert.Nil(string.find(skipSelf(), "in skipSelf", 1, true))
  end)

  it("common lua errors", function()
    assert.Error(function() return math.sin() end, "bad argument #1")
    assert.Error(function() return math.sin(io.input()) end, "bad argument #1")
    assert.NoError(function() return tostring(1) end)
    assert.Error(function() return tostring() end, "bad argument #1")
    assert.Error(function() return tonumber() end, "bad argument #1")
    assert.Error(function() return assert(false) end, "assertion failed")
    assert.Error(function() return assert(nil) end, "assertion failed")
    assert.Error(function()
      local Var
      local function main()
        NoSuchName(function() Var = 0 end)
      end
      main()
    end, "global 'NoSuchName'")
  end)

  it("common syntax errors", function()
    assert.SyntaxError("table.unpack({}, 1, n=2 ^ 30)", "expected")
    assert.SyntaxError("return;;", "unexpected symbol near ';'")
    assert.SyntaxError("function a (... , ...) end", "expected")
    assert.SyntaxError("function a (, ...) end", "expected")
    assert.SyntaxError("local a = {4\n\n", "'}' expected (to close '{' at line 1)")
  end)

  it("goto break errors", function()
    assert.SyntaxError(
      [[
    ::A:: a = 1
    ::A::
  ]],
      "label 'A' already defined"
    )
    assert.SyntaxError(
      [[
    a = 1
    goto A
    do ::A:: end
  ]],
      "no visible label 'A'"
    )
  end)

  it("table error messages", function()
    assert.Error(function() local a = {} + 1 end, "attempt to perform arithmetic on a table value")
    assert.Error(function() local a = {} | 1 end, "attempt to perform bitwise operation on a table value")
    assert.Error(function() local a = {} < 1 end, "attempt to compare table with number")
    assert.Error(function() local a = {} <= 1 end, "attempt to compare table with number")
  end)

  it("better error messages", function()
    assert.Error(function()
      local bbbb = 2
      local aaa = math.sin(3) + bbbb(3)
    end, "attempt to call a number value %(local 'bbbb'%)")
    assert.Error(function()
      local aaa = {}
      do
        local aaa = 1
      end
      aaa:bbbb(3)
    end, "attempt to call a nil value %(method 'bbbb'%)")
    assert.Error(function()
      local a = {}
      a.bbbb(3)
    end, "attempt to call a nil value %(field 'bbbb'%)")
    assert.Error(function()
      local aaa = { 13 }
      aaa[1](3)
    end, "attempt to call a number value %(field 'integer index'%)")
    assert.Error(function() local a = 1 .. {} end, "attempt to concatenate a table value")
    assert.Error(function()
      local a = { _ENV = {} }
      local b = a._ENV.x + 1
    end, "attempt to perform arithmetic on a nil value %(field 'x'%)")
  end)

  it("call errors", function()
    assert.Error(function()
      local a
      a(13)
    end, "attempt to call a nil value %(local 'a'%)")
    assert.Error(function()
      local a = setmetatable({}, { __add = 34 })
      a = a + 1
    end, "attempt to call a number value %(metamethod 'add'%)")
    assert.Error(function()
      local a = setmetatable({}, { __lt = {} })
      a = a > a
    end, "attempt to call a table value %(metamethod 'lt'%)")
    assert.Error(function() local a = setmetatable({}, { __index = 10 }).x end, "attempt to index a number value")
    assert.Error(function()
      local a = {}
      return a.bbbb(3)
    end, "attempt to call a nil value %(field 'bbbb'%)")
    assert.Error(function()
      local aaa = {}
      do
        local aaa = 1
      end
      return aaa:bbbb(3)
    end, "attempt to call a nil value %(method 'bbbb'%)")
    assert.Error(function() local aaa = #print end, "length of a function value")
    assert.Error(function() local aaa = #3 end, "length of a number value")
    assert.Error(function() aaa.bbb:ddd(9) end, "attempt to index a nil value %(global 'aaa'%)")
    assert.Error(function()
      local aaa = { bbb = 1 }
      aaa.bbb:ddd(9)
    end, "attempt to index a number value %(field 'bbb'%)")
    assert.Error(function()
      local aaa = { bbb = {} }
      aaa.bbb:ddd(9)
    end, "attempt to call a nil value %(method 'ddd'%)")
    assert.Error(function()
      local a, b, c
      (function() a = b + 1.1 end)()
    end, "attempt to perform arithmetic on a nil value %(upvalue 'b'%)")
    assert.NoError(function()
      local aaa = { bbb = { ddd = next } }
      return aaa.bbb:ddd(nil)
    end)
  end)

  it("upvalues", function()
    assert.Error(function()
      local a, b, cc
      (function() a = cc[1] end)()
    end, "upvalue 'cc'")
    assert.Error(function()
      local a, b, cc
      (function() a.x = 1 end)()
    end, "upvalue 'a'")
    assert.Error(function()
      local a, b, cc
      (function() a.x = 1 end)()
    end, "upvalue 'a'")
    assert.Error(function()
      local _ENV = { x = {} }
      a = a + 1
    end, "global 'a'")
    assert.Error(function()
      BB = 1
      local aaa = {}
      x = aaa + BB
    end, "local 'aaa'")
    assert.Error(function()
      aaa = {}
      x = 3.3 / aaa
    end, "global 'aaa'")
    assert.Error(function()
      aaa = 2
      BB = nil
      x = aaa * BB
    end, "global 'BB'")
    assert.Error(function()
      aaa = {}
      x = -aaa
    end, "global 'aaa'")
  end)

  it("short circuit", function()
    assert.Error(function()
      aaa = 1
      local aaa, bbbb = 2, 3
      aaa = math.sin(1) and bbbb(3)
    end, "local 'bbbb'")
    assert.Error(function()
      aaa = 1
      local aaa, bbbb = 2, 3
      aaa = bbbb(1) or aaa(3)
    end, "local 'bbbb'")
    assert.Error(function()
      local a, b, c, f = 1, 1, 1
      f((a and b) or c)
    end, "local 'f'")
    assert.Error(function()
      local a, b, c = 1, 1, 1
      ((a and b) or c)()
    end, "call a number value")
    assert.Error(function() print(print < 10) end, "function with number")
    assert.Error(function() print(print < print) end, "two function values")
    assert.Error(function() print("10" < 10) end, "string with number")
    assert.Error(function() print(10 < "10") end, "number with string")
  end)

  it("float int conversion", function()
    assert.Error(function()
      local a = 2.0 ^ 100
      return a << 2
    end, "local 'a'")
    assert.Error(function() return 1 >> 2.0 ^ 100 end, "has no integer representation")
    assert.Error(function() return 10.1 << 2.0 ^ 100 end, "has no integer representation")
    assert.Error(function() return 2.0 ^ 100 & 1 end, "has no integer representation")
    assert.Error(function() return 2.0 ^ 100 & 1e100 end, "has no integer representation")
    assert.Error(function() return 2.0 | 1e40 end, "has no integer representation")
    assert.Error(function() return 2e100 ~ 1 end, "has no integer representation")
    assert.Error(function() return string.sub("a", 2.0 ^ 100) end, "has no integer representation")
    assert.Error(function() return string.rep("a", 3.3) end, "has no integer representation")
    assert.Error(function() return 6e40 & 7 end, "has no integer representation")
    assert.Error(function() return 34 << 7e30 end, "has no integer representation")
    assert.Error(function() return ~-3e40 end, "has no integer representation")
    assert.Error(function() return ~-3.009 end, "has no integer representation")
    assert.Error(function() return 3.009 & 1 end, "has no integer representation")
    assert.Error(function() return 34 >> {} end, "table value")
    assert.Error(function() return 24 // 0 end, "divide by zero")
    assert.Error(function() return 1 % 0 end, "attempt to perform 'n%%0'")
  end)

  it("numeric for loops", function()
    assert.Error(function()
      for i = {}, 10 do
      end
    end, "table")
    assert.Error(function()
      for i = io.stdin, 10 do
      end
    end, "FILE")
    assert.Error(function()
      for i = 1, "x", 10 do
      end
    end, "string")
    assert.Error(function()
      for i = 1, {}, 10 do
      end
    end, "limit")
    assert.Error(function()
      for i = 1, 10, print do
      end
    end, "step")
    assert.Error(function()
      for i = 1, 10, print do
      end
    end, "step")
  end)

  it("named objects", function()
    local a = setmetatable({}, { __name = "My Type" })
    assert.Eq(tostring(a), "My Type")
    assert.Error(function() io.input(a) end, "%(FILE%* or string expected, got My Type%)")
    assert.Error(function() return a + 1 end, "on a My Type value")
    assert.Error(function() return ~io.stdin end, "on a FILE%* value")
    assert.Error(function() return a < a end, "two My Type values")
    assert.Error(function() return {} < a end, "table with My Type")
    assert.Error(function() return a < io.stdin end, "My Type with FILE%*")
  end)

  it("errors without debug info", function()
    local f = function(a) return a + 1 end
    f = load(string.dump(f, true))
    assert.Eq(f(3), 4)
    assert.Error(function() return f({}) end, "table value")
    f = function()
      local a
      a = {}
      return a + 2
    end
    f = assert(load(string.dump(f, true)))
    assert.Error(function() return f({}) end, "table value")
  end)

  it("field access const limit", function()
    local lines = {}
    for i = 1, 1000 do
      lines[i] = "aaa = x" .. i
    end
    local s = table.concat(lines, "; ")
    lines = nil

    local check = function(src, msg)
      local fn, err = load(src)
      assert.Nil(err)
      assert.Error(fn, msg)
    end

    check(s .. "; aaa = bbb + 1", "global 'bbb'")
    check("local _ENV=_ENV;" .. s .. "; aaa = bbb + 1", "global 'bbb'")
    check(s .. "; local t = {}; aaa = t.bbb + 1", "field 'bbb'")
    check(s .. "; local t = {}; t:bbb()", "field 'bbb'")
  end)

  it("concat errors", function()
    assert.Error(function() return print .. "a" end, "concatenate")
    assert.Error(function() return "a" .. false end, "concatenate")
    assert.Error(function() return {} .. 2 end, "concatenate")
  end)

  it("index calls", function()
    assert.Error(function()
      local aaa = {}
      setmetatable(aaa, { __index = string })
      aaa:sub()
    end, "bad argument #1 to 'string.sub' %(string expected, got table%)")
    assert.Error(function()
      local aaa = {}
      setmetatable(aaa, { __index = string })
      return string.sub("a", {})
    end, "#2")
    assert.Error(function()
      local aaa = {}
      setmetatable(aaa, { __index = string })
      return ("a"):sub({})
    end, "#2")
    assert.Error(function() table.sort({ 1, 2, 3 }, table.sort) end, "'table.sort'")
    assert.Error(function() string.gsub("s", "s", setmetatable) end, "'setmetatable'")
  end)

  it("coroutine errors", function()
    local function f()
      local c = coroutine.create(f)
      local _, b = coroutine.resume(c)
      return b
    end
    local res = f()
    assert.Contains(res, "C stack overflow")
    assert.Error(function() coroutine.yield() end, "outside a coroutine")
    f = coroutine.wrap(function() table.sort({ 1, 2, 3 }, coroutine.yield) end)
    assert.Error(f, "yield across")
  end)

  it("error line", function()
    local function lineerror(s, l)
      local _, msg = pcall(load(s))
      assert.Eq(l, tonumber(string.match(msg, ":(%d+):")))
    end
    lineerror("local a\n for i=1,'a' do \n print(i) \n end", 2)
    lineerror("\n local a \n for k,v in 3 \n do \n print(k) \n end", 3)
    lineerror("\n\n for k,v in \n 3 \n do \n print(k) \n end", 4)
    lineerror("function a.x.y ()\na=a+1\nend", 1)
    lineerror("a = \na\n+\n{}", 3)
    lineerror("a = \n3\n+\n(\n4\n/\nprint)", 6)
    lineerror("a = \nprint\n+\n(\n4\n/\n7)", 3)
    lineerror("a\n=\n-\n\nprint\n;", 3)
    lineerror(
      [[
a
(     -- <<
23)
]],
      2
    )
    lineerror(
      [[
local a = {x = 13}
a
.
x
(     -- <<
23
)
]],
      5
    )
    lineerror(
      [[
local a = {x = 13}
a
.
x
(
23 + a
)
]],
      6
    )
    local p = [[
  function g() f() end
  function f(x) error('a', XX) end
g()
]]
    XX = 3
    lineerror(p, 3)
    XX = 0
    lineerror(p, nil)
    XX = 1
    lineerror(p, 2)
    XX = 2
    lineerror(p, 1)

    lineerror(
      [[
local b = false
if not b then
  error 'test'
end]],
      3
    )

    lineerror(
      [[
local b = false
if not b then
  if not b then
    if not b then
      error 'test'
    end
  end
end]],
      5
    )

    -- bug in 5.4.0
    lineerror(
      [[
  local a = 0
  local b = 1
  local c = b % a
]],
      3
    )

    do
      local s = string.format("%s return __A.x", string.rep("\n", 300))
      lineerror(s, 301)
    end
  end)

  it("non string errors", function()
    local tbl = {}
    assert.Error(function() error(tbl) end, tbl)
    assert.Error(function() error(nil) end, nil)
    assert.Error(function() assert(false, "X", tbl) end, "X")
    assert.Error(function() assert(false) end, "assertion failed!")
    assert.Error(function() assert(false, tbl) end, tbl)
    assert.Error(function() assert(false, nil) end, nil)
    assert.Error(function() assert() end, "value expected")
  end)

  it("xpcall args", function()
    local function f() error({ msg = "x" }) end
    local res, msg = xpcall(f, function(r) return { msg = r.msg .. "y" } end)
    assert.False(res)
    assert.Eq(msg.msg, "xy")
    local a, b, c = xpcall(string.find, error, "alo", "al")
    assert.True(a)
    assert.Eq(b, 1)
    assert.Eq(c, 2)
    a, b, c = xpcall(string.find, function(x) return {} end, true, "al")
    assert.False(a)
    assert.IsTable(b)
    assert.Nil(c)
  end)

  it("syntax limits", function()
    local function testrep(init, rep, close, repc, finalresult)
      local s = init .. string.rep(rep, 100) .. close .. string.rep(repc, 100)
      local res, _ = load(s)
      assert.NotNil(res)
      if finalresult then assert.Eq(res(), finalresult) end
      s = init .. string.rep(rep, 500)
      local res, msg = load(s)
      assert.Nil(res)
      assert.True(string.find(msg, "too many") ~= nil or string.find(msg, "overflow") ~= nil, msg)
    end

    testrep("local a; a", ",a", "= 1", ",1")
    testrep("local a; a=", "{", "0", "}")
    testrep("return ", "(", "2", ")", 2)
    testrep("local function a (x) return x end; return ", "a(", "2.2", ")", 2.2)
    testrep("", "do ", "", " end")
    testrep("", "while a do ", "", " end")
    testrep("local a; ", "if a then else ", "", " end")
    testrep("", "function foo () ", "", " end")
    testrep("local a = ''; return ", "a..", "'a'", "", "a")
    testrep("local a = 1; return ", "a^", "a", "", 1)

    local fn, err = load("a = f(x" .. string.rep(",x", 260) .. ")")
    assert.Nil(fn)
    assert.Contains(err, "too many registers")
  end)

  it("upvalue limits", function()
    local lim = 127
    local s = "local function fooA ()\n  local "
    for j = 1, lim do
      s = s .. "a" .. j .. ", "
    end
    s = s .. "b,c\n"
    s = s .. "local function fooB ()\n  local "
    for j = 1, lim do
      s = s .. "b" .. j .. ", "
    end
    s = s .. "b\n"
    s = s .. "function fooC () return b+c"
    local c = 1 + 2
    for j = 1, lim do
      s = s .. "+a" .. j .. "+b" .. j
      c = c + 2
    end
    s = s .. "\nend  end end"
    local _, b = load(s)
    assert.Greater(c, 255)
    assert.Contains(b, "too many upvalues")
  end)

  it("local variables limits", function()
    local s = "\nfunction foo ()\n  local "
    for j = 1, 300 do
      s = s .. "a" .. j .. ", "
    end
    local _, b = load(s .. "b\n")
    assert.Contains(b, "too many local variables")
  end)

  it("error position", function()
    local _, msg = pcall(function() error("from lua") end)
    assert.True(string.find(msg, "errors_test.lua:%d+: from lua"), msg)

    local function raise() error("level two", 2) end
    local line = debug.getinfo(1).currentline + 1
    _, msg = pcall(function() raise() end)
    assert.Contains(msg, "errors_test.lua:" .. line .. ": level two")

    assert.Eq({ false, "from go" }, { pcall(error, "from go") })
  end)

  local function countingHandler()
    local calls = {}
    return calls, function(msg)
      calls[#calls + 1] = msg
      return "handled:" .. tostring(msg)
    end
  end

  it("xpcall handler runs before close", function()
    local log = {}
    local ok, err = xpcall(function()
      local a <close> = setmetatable({}, { __close = function(_, e) log[#log + 1] = "close:" .. e end })
      error("boom", 0)
    end, function(msg)
      log[#log + 1] = "handler:" .. msg
      return "H"
    end)
    assert.False(ok)
    assert.Eq("H", err)
    assert.Eq({ "handler:boom", "close:H" }, log)
  end)

  it("xpcall handler sees error frame", function()
    local names = {}
    xpcall(function()
      local function failing() error("x") end
      failing()
    end, function()
      for level = 1, 10 do
        local info = debug.getinfo(level)
        if not info then break end
        names[#names + 1] = info.name
      end
    end)
    assert.Contains(names, "failing")
  end)

  it("xpcall handler called once through nested calls", function()
    local calls, handler = countingHandler()
    local obj = setmetatable({}, { __index = function() error("idx", 0) end })
    assert.Eq({ false, "handled:idx" }, { xpcall(function() return obj.x end, handler) })
    assert.Eq({ "idx" }, calls)

    calls, handler = countingHandler()
    local sortErr = function()
      table.sort({ 3, 2, 1 }, function() error("cmp", 0) end)
    end
    assert.Eq({ false, "handled:cmp" }, { xpcall(sortErr, handler) })
    assert.Eq({ "cmp" }, calls)
  end)

  it("xpcall handler error is returned", function()
    assert.Eq({ false, "in handler" }, { xpcall(error, function() error("in handler", 0) end, "x") })
  end)

  it("inner pcall keeps outer handler unused", function()
    local calls, handler = countingHandler()
    assert.Eq({ true, false, "inner" }, { xpcall(function() return pcall(error, "inner", 0) end, handler) })
    assert.Empty(calls)
  end)

  it("xpcall handler after yield", function()
    local log = {}
    local co = coroutine.wrap(function()
      return xpcall(function()
        local a <close> = setmetatable({}, { __close = function(_, e) log[#log + 1] = "close:" .. e end })
        coroutine.yield()
        error("late", 0)
      end, function(msg)
        log[#log + 1] = "handler:" .. msg
        return "H"
      end)
    end)
    co()
    assert.Eq({ false, "H" }, { co() })
    assert.Eq({ "handler:late", "close:H" }, log)
  end)
end)
