describe("locals", function()
  local function func2close(f, x, y)
    local obj = setmetatable({}, { __close = f })
    if x then return x, obj, y end
    return obj
  end

  local function stack(n) n = ((n == 0) or stack(n - 1)) end

  it("assigning nil to locals", function()
    local function f(x)
      x = nil
      return x
    end
    assert.Nil(f(10))

    local function g()
      local x
      return x
    end
    assert.Nil(g(10))

    local function h(x)
      x = nil
      local y
      return x, y
    end
    assert.Nil(h(10))
    assert.Nil(select(2, h(20)))
  end)

  it("shadowing in blocks", function()
    local i = 10
    do
      local i = 100
      assert.Eq(100, i)
    end
    do
      local i = 1000
      assert.Eq(1000, i)
    end
    assert.Eq(10, i)
    if i ~= 10 then
      local i = 20
    else
      local i = 30
      assert.Eq(30, i)
    end
  end)

  it("loaded local is not global", function()
    _G.a = nil
    load("local a = {}")()
    assert.Nil(_G.a)
  end)

  it("many locals", function()
    local function f(a)
      local _1, _2, _3, _4, _5
      local _6, _7, _8, _9, _10
      local x = 3
      local b = a
      local c, d = a, b
      if d == b then
        local x = "q"
        x = b
        assert.Eq(2, x)
      else
        fail("unreachable")
      end
      assert.Eq(3, x)
      local f = 10
    end
    f(2)
  end)

  it("repeat until sees body locals", function()
    local a
    repeat
      local b
      a, b = 1, 2
      assert.Eq(b, a + 1)
    until a + b == 3
  end)

  it("load with env", function()
    local c = {}
    local f = load("a = 3", nil, nil, c)
    assert.Nil(c.a)
    f()
    assert.Eq(3, c.a)
  end)

  it("arithmetic limits", function()
    local i = 2
    local p = 4 -- p == 2^i
    repeat
      for j = -3, 3 do
        assert(load(string.format("local a=%s; a=a+%s; assert(a ==2^%s)", j, p - j, i), ""))()
        assert(load(string.format("local a=%s; a=a-%s; assert(a==-2^%s)", -j, p - j, i), ""))()
        assert(load(string.format("local a,b=0,%s; a=b-%s; assert(a==-2^%s)", -j, p - j, i), ""))()
      end
      p = 2 * p
      i = i + 1
    until p <= 0
  end)

  it("lexical environments", function()
    assert.Eq(_G, _ENV)
    local dummy
    local _ENV = (function(...) return ... end)(_G, dummy)
    do
      local _ENV = { assert = assert }
      assert(true)
    end
    local mt = { _G = _G }
    local foo, x
    A = false -- "declare" A
    do
      local _ENV = mt
      function foo(x)
        A = x
        do
          local _ENV = _G
          A = 1000
        end
        return function(x) return A .. x end
      end
    end
    x = foo("hi")
    assert.Eq("hi", mt.A)
    assert.Eq(1000, A)
    assert.Eq(mt.A .. "*", x("*"))

    do
      local _ENV = { assert = assert, A = 10 }
      do
        local _ENV = { assert = assert, A = 20 }
        assert(A == 20)
        x = A
      end
      assert(A == 10 and x == 20)
    end
    assert.Eq(20, x)
    A = nil
  end)

  it("constants", function()
    local a <const>, b, c <const> = 10, 20, 30
    b = a + c + b -- 'b' is not constant
    assert.Eq(10, a)
    assert.Eq(60, b)
    assert.Eq(30, c)
    local function checkro(name, code)
      local st, msg = load(code)
      assert.Nil(st)
      assert.Contains(msg, string.format("attempt to assign to const variable '%s'", name))
    end
    checkro("y", "local x, y <const>, z = 10, 20, 30; x = 11; y = 12")
    checkro("x", "local x <const>, y, z <const> = 10, 20, 30; x = 11")
    checkro("z", "local x <const>, y, z <const> = 10, 20, 30; y = 10; z = 11")
    checkro("foo", "local foo <const> = 10; function foo() end")
    checkro("foo", "local foo <const> = {}; function foo() end")
    checkro("z", "local a, z <const>, b = 10; function foo() a = 20; z = 32; end")
    checkro("var1", "local a, var1 <const> = 10; function foo() a = 20; z = function () var1 = 12; end  end")
  end)

  it("close order", function()
    local a = {}
    do
      local b <close> = false -- not to be closed
      local x <close> = setmetatable({ "x" }, {
        __close = function(self) a[#a + 1] = self[1] end,
      })
      local w, y <close>, z = func2close(function(self, err)
        assert.Nil(err)
        a[#a + 1] = "y"
      end, 10, 20)
      local c <close> = nil -- not to be closed
      a[#a + 1] = "in"
      assert.Eq(10, w)
      assert.Eq(20, z)
    end
    a[#a + 1] = "out"
    assert.Eq({ "in", "y", "x", "out" }, a)
  end)

  it("closing keeps return values", function()
    local X = false
    local x, closescope = func2close(function(_, msg)
      stack(10)
      assert.Nil(msg)
      X = true
    end, 100)
    assert.Eq(100, x)
    x = 101 -- 'x' is not read-only

    local function foo(x)
      local _ <close> = closescope
      return x, X, 23
    end
    assert.Eq({ 1.5, false, 23 }, { foo(1.5) })
    assert.True(X)

    X = false
    foo = function()
      local _ <close> = func2close(function(_, msg) assert.Nil(msg) end)
      local _ <close> = closescope
      local y = 15
      return y
    end
    assert.Eq(15, foo())
    assert.True(X)

    X = false
    foo = function()
      local x <close> = closescope
      return x
    end
    assert.Eq(closescope, foo())
    assert.True(X)
  end)

  it("close with compile time constants", function()
    local flag = false
    local x = setmetatable({}, {
      __close = function()
        assert.False(flag)
        flag = true
      end,
    })
    local y <const> = nil
    local z <const> = nil
    do
      local a <close> = x
    end
    assert.True(flag)
  end)

  it("close in for loop with constants", function()
    local flag = false
    local x = setmetatable({}, {
      __close = function()
        assert.False(flag)
        flag = true
      end,
    })
    local function a()
      return function() return nil end, nil, nil, x
    end
    local v <const> = 1
    local w <const> = 1
    local x <const> = 1
    local y <const> = 1
    local z <const> = 1
    for k in a() do
      a = k
    end
    assert.True(flag)
  end)

  it("no tail call in close scope", function()
    local X, Y
    local function foo()
      local _ <close> = func2close(function() Y = 10 end)
      assert.True(X == true and Y == nil) -- 'X' not closed yet
      return 1, 2, 3
    end
    local function bar()
      local _ <close> = func2close(function() X = false end)
      X = true
      do
        return foo() -- not a tail call!
      end
    end
    assert.Eq({ 1, 2, 3 }, { bar() })
    assert.False(X)
    assert.Eq(10, Y)
  end)

  it("no tail call in for close scope", function()
    local closed = false
    local function foo()
      return function() return true end, 0, 0, func2close(function() closed = true end)
    end
    local function tail() return closed end
    local function foo1()
      for k in foo() do
        return tail()
      end
    end
    assert.False(foo1())
    assert.True(closed)
  end)

  it("break closes for value", function()
    local closed = false
    local o1 = setmetatable({}, { __close = function() closed = true end })
    for k, v in next, {}, nil, o1 do
      local function f() return k end -- create an upvalue
      break
    end
    assert.True(closed)
  end)

  it("errors in close original in close", function()
    local function foo()
      local x <close> = func2close(function(_, msg)
        assert.Contains(msg, "@y")
        error("@x")
      end)
      local x1 <close> = func2close(function(_, msg) assert.Contains(msg, "@y") end)
      local gc <close> = func2close(function() collectgarbage() end)
      local y <close> = func2close(function(_, msg)
        assert.Contains(msg, "@z")
        error("@y")
      end)
      local z <close> = func2close(function(_, msg)
        assert.Nil(msg)
        error("@z")
      end)
      return 200
    end
    local _, msg = pcall(foo, false)
    assert.Contains(msg, "@x")
  end)

  it("errors in close original in body", function()
    local function foo()
      local x <close> = func2close(function(_, msg) assert.Contains(msg, "@x1") end)
      local x1 <close> = func2close(function(_, msg)
        assert.Contains(msg, "@y")
        error("@x1")
      end)
      local gc <close> = func2close(function() collectgarbage() end)
      local y <close> = func2close(function(_, msg)
        assert.Contains(msg, "@z")
        error("@y")
      end)
      local first = true
      local z <close> = func2close(function(_, msg)
        -- 'z' close is called once
        assert.True(first)
        assert.Eq(4, msg)
        first = false
        error("@z")
      end)
      error(4) -- original error
    end
    local _, msg = pcall(foo, true)
    assert.Contains(msg, "@x1")
  end)

  it("error leaving block with traceback", function()
    local function foo()
      do
        local x1 <close> = func2close(function(_, msg)
          assert.Contains(msg, "@X")
          error("@Y")
        end)
        local x123 <close> = func2close(function(_, msg)
          assert.Nil(msg)
          error("@X")
        end)
      end
      fail("should not run")
    end
    local _, msg = xpcall(foo, debug.traceback)
    assert.True(string.match(msg, "^[^ ]* @Y"), msg)

    local function bar()
      local x123 <close> = func2close(function() error("@x123") end)
    end
    _, msg = xpcall(bar, debug.traceback)
    assert.True(string.match(msg, "^[^ ]* @x123"), msg)
  end)

  it("non closable values", function()
    local function foo()
      local x <close> = {}
      fail("should not run")
    end
    local stat, msg = pcall(foo)
    assert.False(stat)
    assert.Contains(msg, "variable 'x' got a non-closable value")

    local function bar()
      local xyz <close> = setmetatable({}, { __close = print })
      getmetatable(xyz).__close = nil -- remove metamethod
    end
    stat, msg = pcall(bar)
    assert.False(stat)
    assert.Contains(msg, "metamethod 'close'")

    local function baz()
      local a1 <close> = func2close(function(_, msg)
        assert.Contains(msg, "number value")
        error(12)
      end)
      local a2 <close> = setmetatable({}, { __close = print })
      local a3 <close> = func2close(function(_, msg)
        assert.Nil(msg)
        error(123)
      end)
      getmetatable(a2).__close = 4 -- invalidate metamethod
    end
    stat, msg = pcall(baz)
    assert.False(stat)
    assert.Eq(12, msg)
  end)

  it("close inside close methods", function()
    local track = {}
    local function foo()
      local x <close> = func2close(function()
        local xx <close> = func2close(function(_, msg)
          assert.Nil(msg)
          track[#track + 1] = "xx"
        end)
        track[#track + 1] = "x"
      end)
      track[#track + 1] = "foo"
      return 20, 30, 40
    end
    assert.Eq({ 20, 30, 40 }, { foo() })
    assert.Eq({ "foo", "x", "xx" }, track)

    track = {}
    local function bar()
      local x0 <close> = func2close(function(_, msg)
        assert.Eq(202, msg)
        track[#track + 1] = "x0"
      end)
      local x <close> = func2close(function()
        local xx <close> = func2close(function(_, msg)
          assert.Eq(101, msg)
          track[#track + 1] = "xx"
          error(202)
        end)
        track[#track + 1] = "x"
        error(101)
      end)
      track[#track + 1] = "foo"
      return 20, 30, 40
    end
    local st, msg = pcall(bar)
    assert.False(st)
    assert.Eq(202, msg)
    assert.Eq({ "foo", "x", "xx", "x0" }, track)
  end)

  it("close high in the stack", function()
    local function overflow(n) overflow(n + 1) end
    local function errorh(m)
      assert.Contains(m, "stack overflow")
      local x <close> = func2close(function(o) o[1] = 10 end)
      return x
    end
    local flag
    local st, obj
    local co = coroutine.wrap(function()
      local y <close> = func2close(function(obj, msg)
        assert.Nil(msg)
        obj[1] = 100
        flag = obj
      end)
      st, obj = xpcall(overflow, errorh, 0)
    end)
    co()
    assert.False(st)
    assert.Eq(10, obj[1])
    assert.Eq(100, flag[1])
  end)

  it("yield inside close methods", function()
    local trace = {}
    local co = coroutine.wrap(function()
      trace[#trace + 1] = "nowX"
      local x <close> = func2close(function(_, msg)
        assert.Nil(msg)
        trace[#trace + 1] = "x1"
        coroutine.yield("x")
        trace[#trace + 1] = "x2"
      end)
      return pcall(function()
        do
          local z <close> = func2close(function(_, msg)
            assert.Nil(msg)
            trace[#trace + 1] = "z1"
            coroutine.yield("z")
            trace[#trace + 1] = "z2"
          end)
        end
        trace[#trace + 1] = "nowY"
        local y <close> = func2close(function(_, msg)
          assert.Nil(msg)
          trace[#trace + 1] = "y1"
          coroutine.yield("y")
          trace[#trace + 1] = "y2"
        end)
        return 10, 20, 30
      end)
    end)
    assert.Eq("z", co())
    assert.Eq("y", co())
    assert.Eq("x", co())
    assert.Eq({ true, 10, 20, 30 }, { co() })
    assert.Eq({ "nowX", "z1", "z2", "nowY", "y1", "y2", "x1", "x2" }, trace)
  end)

  it("yield inside close while returning", function()
    local extrares
    local function check(body, extra, ...)
      local expected = table.pack(...)
      local co = coroutine.wrap(body)
      if extra then extrares = co() end
      local res = table.pack(co()) -- runs until yield inside '__close'
      assert.Eq(2, res.n)
      assert.Nil(res[2])
      local res2 = table.pack(co()) -- runs until end of function
      assert.Eq(expected.n, res2.n)
      for i = 1, #expected do
        if expected[i] == "x" then
          assert.Eq(res[1], res2[i]) -- value that was closed
        else
          assert.Eq(expected[i], res2[i])
        end
      end
    end

    local function foo()
      local x <close> = func2close(coroutine.yield)
      local extra <close> = func2close(function(self)
        assert.Eq(extrares, self)
        coroutine.yield(100)
      end)
      extrares = extra
      return table.unpack({ 10, x, 30 })
    end
    check(foo, true, 10, "x", 30)
    assert.Eq(100, extrares)

    check(function()
      local x <close> = func2close(coroutine.yield)
      return
    end, false)

    check(function()
      local x <close> = func2close(coroutine.yield)
      local y, z = 20, 30
      return x
    end, false, "x")

    check(function()
      local x <close> = func2close(coroutine.yield)
      local extra <close> = func2close(coroutine.yield)
      return table.unpack({}, 1, 100) -- 100 nils
    end, true, table.unpack({}, 1, 100))
  end)

  it("yield inside close after error", function()
    local co = coroutine.wrap(function()
      local function foo(err)
        local z <close> = func2close(function(_, msg)
          assert.True(msg == nil or msg == err + 20)
          coroutine.yield("z")
          return 100, 200
        end)
        local y <close> = func2close(function(_, msg)
          assert.True(msg == err or (msg == nil and err == 1))
          coroutine.yield("y")
          if err then error(err + 20) end
        end)
        local x <close> = func2close(function(_, msg)
          assert.True(msg == err or (msg == nil and err == 1))
          coroutine.yield("x")
          return 100, 200
        end)
        if err == 10 then error(err) end
        return 10, 20
      end
      coroutine.yield(pcall(foo, nil)) -- no error
      coroutine.yield(pcall(foo, 1)) -- error in __close
      return pcall(foo, 10) -- 'foo' will raise an error
    end)

    for _, finish in ipairs({ { true, 10, 20 }, { false, 21 }, { false, 30 } }) do
      assert.Eq({ "x" }, { co() })
      assert.Eq({ "y" }, { co() })
      assert.Eq({ "z" }, { co() })
      assert.Eq(finish, { co() })
    end
  end)

  it("error in wrapped coroutine closes variables", function()
    local x, y = false, false
    local co = coroutine.wrap(function()
      local xv <close> = func2close(function() x = true end)
      do
        local yv <close> = func2close(function() y = true end)
        coroutine.yield(100) -- yield doesn't close variable
      end
      coroutine.yield(200) -- yield doesn't close variable
      error(23) -- error does
    end)
    assert.Eq(100, co())
    assert.False(x or y)
    assert.Eq(200, co())
    assert.False(x)
    assert.True(y)
    local a, b = pcall(co)
    assert.False(a)
    assert.Eq(23, b)
    assert.True(x and y)
  end)

  it("errors closing wrapped coroutine", function()
    local x = 0
    local co = coroutine.wrap(function()
      local xx <close> = func2close(function(_, msg)
        x = x + 1
        assert.Contains(msg, "@XXX")
        error("@YYY")
      end)
      local xv <close> = func2close(function()
        x = x + 1
        error("@XXX")
      end)
      coroutine.yield(100)
      error(200)
    end)
    assert.Eq(100, co())
    assert.Eq(0, x)
    local st, msg = pcall(co)
    assert.Eq(2, x)
    assert.False(st)
    assert.Contains(msg, "@YYY")

    local y = 0
    x = 0
    co = coroutine.wrap(function()
      local xx <close> = func2close(function(_, err)
        y = y + 1
        assert.Contains(err, "XXX")
        error("YYY")
      end)
      local xv <close> = func2close(function()
        x = x + 1
        error("XXX")
      end)
      coroutine.yield(100)
      return 200
    end)
    assert.Eq(100, co())
    assert.Eq(0, x)
    st, msg = pcall(co)
    assert.Eq(1, x)
    assert.Eq(1, y)
    assert.False(st)
    assert.True(string.find(msg, "%w+%.%w+:%d+: YYY"), msg)
  end)

  it("close in generic for", function()
    local numopen = 0
    local function open(x)
      numopen = numopen + 1
      return function()
        x = x - 1
        if x > 0 then return x end
      end,
        nil,
        nil,
        func2close(function() numopen = numopen - 1 end)
    end

    local s = 0
    for i in open(10) do
      s = s + i
    end
    assert.Eq(45, s)
    assert.Eq(0, numopen)

    s = 0
    for i in open(10) do
      if i < 5 then break end
      s = s + i
    end
    assert.Eq(35, s)
    assert.Eq(0, numopen)

    s = 0
    for i in open(10) do
      for j in open(10) do
        if i + j < 5 then goto endloop end
        s = s + i
      end
    end
    ::endloop::
    assert.Eq(375, s)
    assert.Eq(0, numopen)
  end)

  it("const upvalues as index operands", function()
    local k <const> = "key"
    local v <const> = "val"
    local tbl = { key = 42 }
    local function get(o) return o[k] end
    local function build()
      local junk = "junk"
      return { x = v, [k] = junk }
    end
    assert.Eq(42, get(tbl))
    assert.Eq({ x = "val", key = "junk" }, build())
  end)

  it("folded const values", function()
    local i <const> = 2 * 3 + 1
    local f <const> = 1.5
    local s <const> = "str"
    local b <const> = false
    local n <const> = nil
    assert.Eq(7, i)
    assert.Eq("integer", math.type(i))
    assert.Eq(1.5, f)
    assert.Eq("strstr", s .. s)
    assert.True(not b)
    assert.Nil(n)
    local function nested() return i + f, s end
    assert.Eq({ 8.5, "str" }, { nested() })
  end)

  it("folded const in local list", function()
    local function two() return 2, 3 end
    local a <const>, b, c = 1, two()
    assert.Eq({ 1, 2, 3 }, { a, b, c })
    local d, e <const>, g = 1
    assert.Eq({ 1 }, { d, e, g })
    local tbl <const>, x <const> = {}, 5
    tbl.x = x
    assert.Eq(5, tbl.x)
  end)

  it("folded const shadowing", function()
    local x = 1
    do
      local x <const> = 2
      assert.Eq(2, x)
      local x = 3
      assert.Eq(3, x)
    end
    assert.Eq(1, x)
    local y <const> = 1
    local function f()
      local y = 2
      return y
    end
    assert.Eq(2, f())
  end)

  it("assign to folded const", function()
    local msg = "attempt to assign to const variable 'x'"
    assert.SyntaxError("local x <const> = 1; x = 2", msg)
    assert.SyntaxError("local x <const> = 1; local function f() x = 2 end", msg)
    assert.SyntaxError("local x <const> = 1; function x() end", msg)
    assert.SyntaxError("local x <const> = 1; x += 1", msg)
    assert.SyntaxError("local x <const> = 1; local y; y, x = 1, 2", msg)
  end)

  it("close with folded const", function()
    local closed = false
    do
      local a <const>, c <close> = 1, func2close(function() closed = true end)
      assert.Eq(1, a)
    end
    assert.True(closed)
  end)
end)
