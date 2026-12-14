describe("coroutine", function()
  local function func2close(f) return setmetatable({}, { __close = f }) end

  it("main", function()
    local main, ismain = coroutine.running()
    assert.Eq(type(main), "thread")
    assert.True(ismain)
    assert.False(coroutine.resume(main))
    assert.False(coroutine.isyieldable(main))
    assert.False(coroutine.isyieldable())
    assert.False(pcall(coroutine.yield))
  end)

  it("trivial errors", function()
    assert(not pcall(coroutine.resume, 0))
    assert(not pcall(coroutine.status, 0))
  end)

  it("multiple yeild arguments", function()
    _G.x = nil
    local f
    local function foo(a, ...)
      local x, y = coroutine.running()
      assert.Eq(x, f)
      assert.Eq(y, false)
      -- next call should not corrupt coroutine (but must fail, as it attempts to resume the running coroutine)
      assert.False(coroutine.resume(f))
      assert.Eq(coroutine.status(f), "running")
      local arg = { ... }
      assert.True(coroutine.isyieldable(x))
      for i = 1, #arg do
        _G.x = { coroutine.yield(table.unpack(arg[i])) }
      end
      return table.unpack(a)
    end

    f = coroutine.create(foo)
    assert.True(coroutine.isyieldable(f))
    assert.Eq(type(f), "thread")
    assert.Eq(coroutine.status(f), "suspended")
    assert.True(string.find(tostring(f), "thread"))

    local s, a, b, c, d
    s, a, b, c, d = coroutine.resume(f, { 1, 2, 3 }, {}, { 1 }, { "a", "b", "c" })
    assert.True(coroutine.isyieldable(f))
    assert.True(s)
    assert.Nil(a)
    assert.Eq(coroutine.status(f), "suspended")

    s, a, b, c, d = coroutine.resume(f)
    assert.Eq({}, _G.x)
    assert.True(s)
    assert.Eq(1, a)
    assert.Nil(b)
    assert.True(coroutine.isyieldable(f))

    s, a, b, c, d = coroutine.resume(f, 1, 2, 3)
    assert.Eq({ 1, 2, 3 }, _G.x)
    assert.True(s)
    assert.Eq("a", a)
    assert.Eq("b", b)
    assert.Eq("c", c)
    assert.Nil(d)

    s, a, b, c, d = coroutine.resume(f, "xuxu")
    assert.Eq({ "xuxu" }, _G.x)
    assert.True(s)
    assert.Eq(1, a)
    assert.Eq(2, b)
    assert.Eq(3, c)
    assert.Nil(d)
    assert.Eq(coroutine.status(f), "dead")

    s, a = coroutine.resume(f, "xuxu")
    assert.False(s)
    assert.True(string.find(a, "dead"))
    assert.Eq(coroutine.status(f), "dead")
    _G.x = nil
  end)

  it("yields in tail calls", function()
    local function foo(i) return coroutine.yield(i) end
    local f = coroutine.wrap(function()
      for i = 1, 10 do
        local got = foo(i)
        assert.Eq(_G.x, got)
      end
      return "a"
    end)
    for i = 1, 10 do
      _G.x = i
      assert.Eq(i, f(i))
    end
    _G.x = "xuxu"
    assert.Eq(f("xuxu"), "a")
    _G.x = nil
  end)

  it("root tail call yield", function()
    local f = coroutine.wrap(function(a) return coroutine.yield(a + 1) end)
    assert.Eq(2, f(1))
    assert.Eq({ "x", "y" }, { f("x", "y") })
  end)

  it("recursive", function()
    local function pf(n, i)
      coroutine.yield(n)
      pf(n * i, i + 1)
    end

    local f, s = coroutine.wrap(pf), 1
    for i = 1, 10 do
      assert.Eq(s, f(1, 1))
      s = s * i
    end
  end)

  it("sieve", function()
    local function gen(n)
      return coroutine.wrap(function()
        for i = 2, n do
          coroutine.yield(i)
        end
      end)
    end

    local function filter(p, g)
      return coroutine.wrap(function()
        while 1 do
          local n = g()
          if n == nil then return end
          if math.fmod(n, p) ~= 0 then coroutine.yield(n) end
        end
      end)
    end

    local x = gen(80)
    local a = {}
    while 1 do
      local n = x()
      if n == nil then break end
      table.insert(a, n)
      x = filter(n, x)
    end

    assert.Len(a, 22)
    assert.Eq(79, a[#a])
  end)

  it("close dead", function()
    local co = coroutine.create(type)
    assert.True(coroutine.resume(co, "testing 'coroutine.close'"))
    assert.Eq("dead", coroutine.status(co))
    local st, msg = coroutine.close(co)
    assert.True(st)
    assert.Nil(msg)
    st, msg = coroutine.close(co)
    assert.True(st)
    assert.Nil(msg)
  end)

  it("close running", function()
    assert.Error(function() coroutine.close(coroutine.running()) end, "running")
  end)

  it("close normal", function()
    local main = coroutine.running()
    coroutine.wrap(function()
      assert.Error(function() coroutine.close(main) end, "normal")
    end)()
  end)

  it("close while closing", function()
    local co
    co = coroutine.create(function()
      local x <close> = func2close(function() coroutine.close(co) end)
      coroutine.yield(20)
    end)
    local st, msg = coroutine.resume(co)
    assert.True(st)
    assert.Eq(20, msg)
    st, msg = coroutine.close(co)
    assert.False(st)
    assert.Contains(msg, "running coroutine")
  end)

  it("close after error", function()
    local co = coroutine.create(error)
    local st, msg = coroutine.resume(co, 100)
    assert.False(st)
    assert.Eq(100, msg)
    st, msg = coroutine.close(co)
    assert.False(st)
    assert.Eq(100, msg)
    st, msg = coroutine.close(co)
    assert.True(st)
    assert.Nil(msg)
  end)

  it("close runs pending close", function()
    local X
    local co = coroutine.create(function()
      local x <close> = func2close(function(_, err)
        assert.Nil(err)
        X = false
      end)
      X = true
      coroutine.yield()
    end)
    coroutine.resume(co)
    assert.True(X)
    assert.True(coroutine.close(co))
    assert.False(X)
    assert.Eq("dead", coroutine.status(co))
  end)

  it("close error chaining", function()
    local x = 0
    local co = coroutine.create(function()
      local y <close> = func2close(function(_, err)
        assert.Eq(111, err)
        x = 200
        error(200)
      end)
      local x <close> = func2close(function(_, err)
        assert.Nil(err)
        error(111)
      end)
      coroutine.yield()
    end)
    coroutine.resume(co)
    assert.Eq(0, x)
    local st, msg = coroutine.close(co)
    assert.False(st)
    assert.Eq("dead", coroutine.status(co))
    assert.Eq(200, msg)
    assert.Eq(200, x)
    st, msg = coroutine.close(co)
    assert.True(st)
    assert.Nil(msg)
  end)

  it("close versus pcall", function()
    local X = false
    local function foo()
      local x <close> = func2close(function(_, err) X = err end)
      error(43)
    end
    local co = coroutine.create(function() return pcall(foo) end)
    local st1, st2, err = coroutine.resume(co)
    assert.True(st1)
    assert.False(st2)
    assert.Eq(43, err)
    assert.Eq(43, X)
  end)

  it("recover from close errors after yield", function()
    local track = {}

    local function h(o)
      local hv <close> = o
      return 1
    end

    local function foo()
      local x <close> = func2close(function(_, msg)
        track[#track + 1] = msg or false
        error(20)
      end)
      local y <close> = func2close(function(_, msg)
        track[#track + 1] = msg or false
        return 1000
      end)
      local z <close> = func2close(function(_, msg)
        track[#track + 1] = msg or false
        error(10)
      end)
      coroutine.yield(1)
      h(func2close(function(_, msg)
        track[#track + 1] = msg or false
        error(2)
      end))
    end

    local co = coroutine.create(pcall)
    local st, res = coroutine.resume(co, foo)
    assert.True(st)
    assert.Eq(1, res)
    local res1, res2
    st, res1, res2 = coroutine.resume(co)
    assert.Eq("dead", coroutine.status(co))
    assert.True(st)
    assert.False(res1)
    assert.Eq(20, res2)
    assert.Eq({ false, 2, 10, 10 }, track)
  end)

  it("yield across go boundary", function()
    local co = coroutine.wrap(function()
      assert.False(pcall(table.sort, { 1, 2, 3 }, coroutine.yield))
      assert.True(coroutine.isyieldable())
      coroutine.yield(20)
      return 30
    end)
    assert.Eq(20, co())
    assert.Eq(30, co())
  end)

  it("yield inside pcall", function()
    local f = function(_, i) return coroutine.yield(i) end
    local f1 = coroutine.wrap(function()
      return xpcall(pcall, function(...) return ... end, function()
        local s = 0
        for i in f, nil, 1 do
          pcall(function() s = s + i end)
        end
        error({ s })
      end)
    end)

    f1()
    for i = 1, 10 do
      assert.Eq(i, f1(i))
    end
    local r1, r2, v = f1(nil)
    assert.True(r1)
    assert.False(r2)
    assert.Eq((10 + 1) * 10 / 2, v[1])
  end)

  it("yield inside xpcall with handler", function()
    local function f(a, b)
      a = coroutine.yield(a)
      error({ a + b })
    end
    local function g(x) return x[1] * 2 end

    local co = coroutine.wrap(function() coroutine.yield(xpcall(f, g, 10, 20)) end)
    assert.Eq(10, co())
    local r, msg = co(100)
    assert.False(r)
    assert.Eq(240, msg)
  end)

  it("unyieldable go call", function()
    local function f(c)
      assert.False(coroutine.isyieldable())
      return c .. c
    end

    local co = coroutine.wrap(function()
      assert.True(coroutine.isyieldable())
      local s = string.gsub("a", ".", f)
      return s
    end)
    assert.Eq("aa", co())
  end)

  it("errors in coroutines", function()
    local function foo()
      coroutine.yield(3)
      error(foo)
    end
    local function goo() foo() end

    local x = coroutine.wrap(goo)
    assert.Eq(3, x())
    local a, b = pcall(x)
    assert.False(a)
    assert.Eq(foo, b)

    x = coroutine.create(goo)
    a, b = coroutine.resume(x)
    assert.True(a)
    assert.Eq(3, b)
    a, b = coroutine.resume(x)
    assert.False(a)
    assert.Eq(foo, b)
    assert.Eq("dead", coroutine.status(x))
    a, b = coroutine.resume(x)
    assert.False(a)
    assert.Contains(b, "dead")
    assert.Eq("dead", coroutine.status(x))
  end)

  it("yield in recursive for loops", function()
    local function all(a, n, k)
      if k == 0 then
        coroutine.yield(a)
      else
        for i = 1, n do
          a[k] = i
          all(a, n, k - 1)
        end
      end
    end

    local a = 0
    for _ in coroutine.wrap(function() all({}, 5, 4) end) do
      a = a + 1
    end
    assert.Eq(5 ^ 4, a)
  end)

  it("access locals of suspended coroutine", function()
    local x = coroutine.wrap(function()
      local a = 10
      local function f()
        a = a + 10
        return a
      end
      while true do
        a = a + 1
        coroutine.yield(f)
      end
    end)

    local f = x()
    assert.Eq(21, f())
    assert.Eq(32, x()())
    assert.Eq(f, x())
    x = nil
    assert.Eq(43, f())
    assert.Eq(53, f())
  end)

  it("resume itself", function()
    local function coFunc(current)
      assert.Eq(current, coroutine.running())
      assert.False(coroutine.resume(current))
      coroutine.yield(10, 20)
      assert.False(coroutine.resume(current))
      coroutine.yield(23)
      return 10
    end

    local co = coroutine.create(coFunc)
    assert.Eq({ true, 10, 20 }, { coroutine.resume(co, co) })
    assert.Eq({ true, 23 }, { coroutine.resume(co, co) })
    assert.Eq({ true, 10 }, { coroutine.resume(co, co) })
    assert.False(coroutine.resume(co, co))
    assert.False(coroutine.resume(co, co))
  end)

  it("resume non suspended", function()
    local A = coroutine.running()
    local B = coroutine.create(function() return coroutine.resume(A) end)
    local st, res = coroutine.resume(B)
    assert.True(st)
    assert.False(res)

    local X = false
    A = coroutine.wrap(function()
      local _ <close> = func2close(function() X = true end)
      return pcall(A, 1)
    end)
    st, res = A()
    assert.False(st)
    assert.Contains(res, "non-suspended")
    assert.True(X)
  end)

  it("close during error reset", function()
    local co
    co = coroutine.wrap(function()
      local x <close> = func2close(function() return pcall(co) end)
      error(111)
    end)
    local st, errobj = pcall(co)
    assert.False(st)
    assert.Eq(111, errobj)
    st, errobj = pcall(co)
    assert.False(st)
    assert.Contains(errobj, "dead coroutine")
  end)

  it("resume normal", function()
    local co1, co2
    co1 = coroutine.create(function() return co2() end)
    co2 = coroutine.wrap(function()
      assert.Eq("normal", coroutine.status(co1))
      assert.False(coroutine.resume(co1))
      coroutine.yield(3)
    end)

    local a, b = coroutine.resume(co1)
    assert.True(a)
    assert.Eq(3, b)
    assert.Eq("dead", coroutine.status(co1))
  end)

  it("infinite recursion", function()
    local a = function(a) coroutine.wrap(a)(a) end
    assert.False(pcall(a, a))
  end)

  it("access locals of erroneous coroutine", function()
    local F
    local x = coroutine.create(function()
      local a = 10
      F = function()
        a = a + 1
        return a
      end
      error("x")
    end)

    assert.False(coroutine.resume(x))
    -- overwrite previous position of local `a'
    assert.False(coroutine.resume(x, 1, 1, 1, 1, 1, 1, 1))
    assert.Eq(11, F())
    assert.Eq(12, F())
  end)

  it("nested pcalls", function()
    local co = coroutine.wrap(function()
      local a = { pcall(pcall, pcall, pcall, pcall, pcall, pcall, pcall, error, "hi") }
      return pcall(assert, table.unpack(a))
    end)
    local a = { co() }
    assert.Eq("hi", a[10])
  end)

  local function val(x)
    if type(x) == "table" then
      return x.x
    else
      return x
    end
  end

  local mt = {
    __eq = function(a, b)
      coroutine.yield(nil, "eq")
      return val(a) == val(b)
    end,
    __lt = function(a, b)
      coroutine.yield(nil, "lt")
      return val(a) < val(b)
    end,
    __le = function(a, b)
      coroutine.yield(nil, "le")
      return a - b <= 0
    end,
    __add = function(a, b)
      coroutine.yield(nil, "add")
      return val(a) + val(b)
    end,
    __sub = function(a, b)
      coroutine.yield(nil, "sub")
      return val(a) - val(b)
    end,
    __mul = function(a, b)
      coroutine.yield(nil, "mul")
      return val(a) * val(b)
    end,
    __div = function(a, b)
      coroutine.yield(nil, "div")
      return val(a) / val(b)
    end,
    __idiv = function(a, b)
      coroutine.yield(nil, "idiv")
      return val(a) // val(b)
    end,
    __pow = function(a, b)
      coroutine.yield(nil, "pow")
      return val(a) ^ val(b)
    end,
    __mod = function(a, b)
      coroutine.yield(nil, "mod")
      return val(a) % val(b)
    end,
    __unm = function(a)
      coroutine.yield(nil, "unm")
      return -val(a)
    end,
    __bnot = function(a)
      coroutine.yield(nil, "bnot")
      return ~val(a)
    end,
    __shl = function(a, b)
      coroutine.yield(nil, "shl")
      return val(a) << val(b)
    end,
    __shr = function(a, b)
      coroutine.yield(nil, "shr")
      return val(a) >> val(b)
    end,
    __band = function(a, b)
      coroutine.yield(nil, "band")
      return val(a) & val(b)
    end,
    __bor = function(a, b)
      coroutine.yield(nil, "bor")
      return val(a) | val(b)
    end,
    __bxor = function(a, b)
      coroutine.yield(nil, "bxor")
      return val(a) ~ val(b)
    end,
    __concat = function(a, b)
      coroutine.yield(nil, "concat")
      return val(a) .. val(b)
    end,
    __index = function(t, k)
      coroutine.yield(nil, "idx")
      return t.k[k]
    end,
    __newindex = function(t, k, v)
      coroutine.yield(nil, "nidx")
      t.k[k] = v
    end,
    __len = function()
      coroutine.yield(nil, "len")
      return 42
    end,
  }

  local function new(x) return setmetatable({ x = x, k = {} }, mt) end

  -- run resumes f until it returns a value, checking the name of each metamethod
  -- that yielded along the way against the expected list.
  local function run(f, expected)
    local i = 1
    local c = coroutine.wrap(f)
    while true do
      local res, stat = c()
      if res then
        assert.Nil(expected[i], "missing yield")
        return res
      end
      assert.Eq(expected[i], stat)
      i = i + 1
    end
  end

  it("yield inside comparison metamethods", function()
    local a, b = new(10), new(12)
    assert.Eq(
      "<",
      run(function()
        if a >= b then
          return ">="
        else
          return "<"
        end
      end, { "le", "sub" })
    )
    assert.Eq(
      "<=",
      run(function()
        if a <= b then
          return "<="
        else
          return ">"
        end
      end, { "le", "sub" })
    )
    assert.Eq(
      "~=",
      run(function()
        if a == b then
          return "=="
        else
          return "~="
        end
      end, { "eq" })
    )
  end)

  it("yield inside arith metamethods", function()
    local a, b = new(10), new(12)
    assert.Eq(2, run(function() return a & b + a end, { "add", "band" }))

    assert.Eq(11, run(function() return 1 + a end, { "add" }))
    assert.Eq(-15, run(function() return a - 25 end, { "sub" }))
    assert.Eq(20, run(function() return 2 * a end, { "mul" }))
    assert.Eq(100, run(function() return a ^ 2 end, { "pow" }))
    assert.Eq(5, run(function() return a / 2 end, { "div" }))
    assert.Eq(4, run(function() return a % 6 end, { "mod" }))
    assert.Eq(3, run(function() return a // 3 end, { "idiv" }))
    assert.Eq(-10, run(function() return -a end, { "unm" }))

    assert.Eq(22, run(function() return a + b end, { "add" }))
    assert.Eq(-2, run(function() return a - b end, { "sub" }))
    assert.Eq(120, run(function() return a * b end, { "mul" }))
    assert.Eq(10 ^ 12, run(function() return a ^ b end, { "pow" }))
    assert.Eq(10 / 12, run(function() return a / b end, { "div" }))
    assert.Eq(10, run(function() return a % b end, { "mod" }))
    assert.Eq(0, run(function() return a // b end, { "idiv" }))

    -- larger constants to use the 'K' opcodes
    local a1000 = new(1000)
    assert.Eq(2000, run(function() return a1000 + 1000 end, { "add" }))
    assert.Eq(-24000, run(function() return a1000 - 25000 end, { "sub" }))
    assert.Eq(20000, run(function() return 2000 * a end, { "mul" }))
    assert.Eq(1, run(function() return a1000 / 1000 end, { "div" }))
    assert.Eq(400, run(function() return a1000 % 600 end, { "mod" }))
    assert.Eq(2, run(function() return a1000 // 500 end, { "idiv" }))
  end)

  it("yield inside bitwise metamethods", function()
    local a, b = new(10), new(12)
    assert.Eq(~10 & 12, run(function() return ~a & b end, { "bnot", "band" }))
    assert.Eq(10 | 12, run(function() return a | b end, { "bor" }))
    assert.Eq(10 ~ 12, run(function() return a ~ b end, { "bxor" }))
    assert.Eq(10 << 12, run(function() return a << b end, { "shl" }))
    assert.Eq(10 >> 12, run(function() return a >> b end, { "shr" }))

    assert.Eq(10 & 12, run(function() return 10 & b end, { "band" }))
    assert.Eq(10 | 2, run(function() return a | 2 end, { "bor" }))
    assert.Eq(10 ~ 2, run(function() return a ~ 2 end, { "bxor" }))
    assert.Eq(10 >> 2, run(function() return a >> 2 end, { "shr" }))
    assert.Eq(1 >> 10, run(function() return 1 >> a end, { "shr" }))
    assert.Eq(10 << 2, run(function() return a << 2 end, { "shl" }))
    assert.Eq(1 << 10, run(function() return 1 << a end, { "shl" }))
    assert.Eq(2 ~ 10, run(function() return 2 ~ a end, { "bxor" }))
  end)

  it("yield inside concat metamethod", function()
    local a, b, c = new(10), new(12), new("hello")
    assert.Eq("1012", run(function() return a .. b end, { "concat" }))
    assert.Eq("1012hello10", run(function() return a .. b .. c .. a end, { "concat", "concat", "concat" }))
    assert.Eq(
      "ab10chello12x",
      run(function() return "a" .. "b" .. a .. "c" .. c .. b .. "x" end, { "concat", "concat", "concat" })
    )
  end)

  -- Every mix of strings, numbers and objects with __concat in chains of 2 to 5
  -- operands must give the same result and metamethod calls when evaluated directly,
  -- inside a coroutine that yields in every __concat, and by a right fold model of
  -- Lua's right associative '..'.
  it("concat matches reference model", function()
    local calls
    local objMt, strMt = {}, {}
    local function repr(v) return type(v) == "table" and ("T" .. v.x) or tostring(v) end
    local function concatMeta(a, b)
      calls[#calls + 1] = repr(a) .. "|" .. repr(b)
      if coroutine.isyieldable() then coroutine.yield() end
      local joined = repr(a) .. repr(b)
      local mt = getmetatable(a) or getmetatable(b)
      if mt == objMt then return setmetatable({ x = joined }, objMt) end
      return joined
    end
    objMt.__concat, strMt.__concat = concatMeta, concatMeta

    local function isConcatable(v) return type(v) == "string" or type(v) == "number" end
    local function model(vals)
      local acc = vals[#vals]
      for i = #vals - 1, 1, -1 do
        if isConcatable(vals[i]) and isConcatable(acc) then
          acc = vals[i] .. acc
        else
          acc = concatMeta(vals[i], acc)
        end
      end
      return acc
    end

    local kinds = { "s", "n", "o", "p" }
    local function operand(kind, i)
      if kind == "s" then
        return "s" .. i
      elseif kind == "n" then
        return i * 1.5
      elseif kind == "o" then
        return setmetatable({ x = "o" .. i }, objMt)
      end
      return setmetatable({ x = "p" .. i }, strMt)
    end

    local checked = 0
    for n = 2, 5 do
      local names = {}
      for i = 1, n do
        names[i] = "v" .. i
      end
      local chunk = load("local " .. table.concat(names, ", ") .. " = ... return " .. table.concat(names, " .. "))
      local combos = 1
      for _ = 1, n do
        combos = combos * #kinds
      end
      for combo = 0, combos - 1 do
        local vals, desc, rest = {}, {}, combo
        for i = 1, n do
          local kind = kinds[rest % #kinds + 1]
          rest = rest // #kinds
          vals[i], desc[i] = operand(kind, i), kind
        end
        local label = table.concat(desc)

        calls = {}
        local expected = repr(model(vals))
        local expectedCalls = calls

        calls = {}
        assert.Eq(expected, repr(chunk(table.unpack(vals, 1, n))), "direct " .. label)
        assert.Eq(expectedCalls, calls, "direct calls " .. label)

        calls = {}
        local co = coroutine.wrap(function() return "done", chunk(table.unpack(vals, 1, n)) end)
        local yields, status, result = -1, nil, nil
        repeat
          status, result = co()
          yields = yields + 1
        until status == "done"
        assert.Eq(expected, repr(result), "coroutine " .. label)
        assert.Eq(expectedCalls, calls, "coroutine calls " .. label)
        assert.Eq(#calls, yields, "yields " .. label)
        checked = checked + 1
      end
    end
    assert.Eq(16 + 64 + 256 + 1024, checked)
  end)

  it("concat yield keeps live registers", function()
    local obj = setmetatable({}, {
      __concat = function(a, b)
        coroutine.yield()
        return (type(a) == "table" and "O" or a) .. (type(b) == "table" and "O" or b)
      end,
    })
    local co = coroutine.wrap(function(x, y)
      local before = x .. y
      local s = before .. obj .. "-" .. obj .. y
      local after = y .. x
      return before, s, after, x, y
    end)
    co("a", "b")
    co()
    assert.Eq({ "ab", "abO-Ob", "ba", "a", "b" }, { co() })
  end)

  it("concat error after yield", function()
    local obj = setmetatable({}, {
      __concat = function()
        coroutine.yield(1)
        error("bad concat", 0)
      end,
    })
    local co = coroutine.wrap(function()
      local ok, err = pcall(function() return "a" .. obj .. "b" end)
      return ok, err, "a" .. "b" .. 1
    end)
    assert.Eq(1, co())
    assert.Eq({ false, "bad concat", "ab1" }, { co() })
  end)

  it("error finishing instruction after yield is catchable", function()
    local obj = setmetatable({}, {
      __concat = function()
        coroutine.yield()
        return {} -- cannot be concatenated with the remaining "a"
      end,
    })
    local co = coroutine.wrap(function()
      local ok, err = pcall(function() return "a" .. obj .. "b" end)
      return ok, err, "still running"
    end)
    co()
    local ok, err, after = co()
    assert.False(ok)
    assert.Contains(err, "attempt to concatenate a table value")
    assert.Eq("still running", after)
  end)

  it("yield inside len metamethod", function()
    local a = new(10)
    assert.Eq(43, run(function() return #a + 1 end, { "len" }))
  end)

  it("yield inside mixed comparisons", function()
    local mt1 = {
      __le = function(a, b)
        coroutine.yield(10)
        return (val(a) <= val(b))
      end,
      __lt = function(a, b)
        coroutine.yield(10)
        return val(a) < val(b)
      end,
    }
    local mt2 = { __lt = mt1.__lt, __le = mt1.__le }

    local co = coroutine.wrap(function()
      local a1 = setmetatable({ x = 1 }, mt1)
      local a2 = setmetatable({ x = 2 }, mt2)
      assert.True(a1 < a2)
      assert.True(a1 <= a2)
      assert.True(1 < a2)
      assert.True(1 <= a2)
      assert.True(2 > a1)
      assert.True(2 >= a2)
      return true
    end)
    local res
    repeat
      res = co()
    until res ~= 10
    assert.True(res)
  end)

  it("yield inside index metamethods", function()
    local a = new(10)
    assert.Eq(
      print,
      run(function()
        a.BB = print
        return a.BB
      end, { "nidx", "idx" })
    )
  end)

  it("yield inside method call", function()
    local obj = new(10)
    obj.k.get = function(self) return self.x end
    assert.Eq(10, run(function() return obj:get() end, { "idx" }))
  end)

  it("yield inside env metamethods", function()
    local g = new(10)
    g.k.BBB = 10
    local f
    do
      local _ENV = g
      f = function()
        AAA = BBB + 1
        return AAA
      end
    end
    assert.Eq(11, run(f, { "idx", "nidx", "idx" }))
    assert.Eq(11, g.k.AAA)
  end)

  it("yield inside for iterator", function()
    local f = function(s, i)
      if i % 2 == 0 then coroutine.yield(nil, "for") end
      if i < s then return i + 1 end
    end

    assert.Eq(
      10,
      run(function()
        local s = 0
        for i in f, 4, 0 do
          s = s + i
        end
        return s
      end, { "for", "for", "for" })
    )
  end)

  it("error after yield inside pcall", function()
    local co = coroutine.wrap(function()
      local ok, err = pcall(function()
        coroutine.yield(1)
        error("boom")
      end)
      return ok, err
    end)
    assert.Eq(1, co())
    local ok, err = co()
    assert.False(ok)
    assert.Contains(err, "boom")
  end)

  it("error after yield inside metamethod", function()
    local obj = setmetatable({}, {
      __add = function()
        coroutine.yield(1)
        error("bad add")
      end,
    })
    local co = coroutine.create(function() return obj + 1 end)
    assert.Eq({ true, 1 }, { coroutine.resume(co) })
    local ok, err = coroutine.resume(co)
    assert.False(ok)
    assert.Contains(err, "bad add")
    assert.Eq("dead", coroutine.status(co))
  end)

  it("pcall varargs", function()
    assert.Eq({ true, 1, 2, 2, 3 }, { pcall(function(a, ...) return a, select("#", ...), ... end, 1, 2, 3) })
    assert.Eq({ true }, { pcall(function(a, b) return a, b end) })
  end)
end)
