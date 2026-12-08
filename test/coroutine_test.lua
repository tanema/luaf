local t = require("internal.runtime.lib.test")
local coroutineTests = {}

local function func2close(f) return setmetatable({}, { __close = f }) end

function coroutineTests.testMain()
  local main, ismain = coroutine.running()
  t.assert.Eq(type(main), "thread")
  t.assert.True(ismain)
  t.assert.False(coroutine.resume(main))
  t.assert.False(coroutine.isyieldable(main))
  t.assert.False(coroutine.isyieldable())
  t.assert.False(pcall(coroutine.yield))
end

function coroutineTests.testTrivialErrors()
  assert(not pcall(coroutine.resume, 0))
  assert(not pcall(coroutine.status, 0))
end

function coroutineTests.testMultipleYeildArguments()
  _G.x = nil
  local f
  local function foo(a, ...)
    local x, y = coroutine.running()
    t.assert.Eq(x, f)
    t.assert.Eq(y, false)
    -- next call should not corrupt coroutine (but must fail, as it attempts to resume the running coroutine)
    t.assert.False(coroutine.resume(f))
    t.assert.Eq(coroutine.status(f), "running")
    local arg = { ... }
    t.assert.True(coroutine.isyieldable(x))
    for i = 1, #arg do
      _G.x = { coroutine.yield(table.unpack(arg[i])) }
    end
    return table.unpack(a)
  end

  f = coroutine.create(foo)
  t.assert.True(coroutine.isyieldable(f))
  t.assert.Eq(type(f), "thread")
  t.assert.Eq(coroutine.status(f), "suspended")
  t.assert.True(string.find(tostring(f), "thread"))

  local s, a, b, c, d
  s, a, b, c, d = coroutine.resume(f, { 1, 2, 3 }, {}, { 1 }, { "a", "b", "c" })
  t.assert.True(coroutine.isyieldable(f))
  t.assert.True(s)
  t.assert.Nil(a)
  t.assert.Eq(coroutine.status(f), "suspended")

  s, a, b, c, d = coroutine.resume(f)
  t.assert.Eq({}, _G.x)
  t.assert.True(s)
  t.assert.Eq(1, a)
  t.assert.Nil(b)
  t.assert.True(coroutine.isyieldable(f))

  s, a, b, c, d = coroutine.resume(f, 1, 2, 3)
  t.assert.Eq({ 1, 2, 3 }, _G.x)
  t.assert.True(s)
  t.assert.Eq("a", a)
  t.assert.Eq("b", b)
  t.assert.Eq("c", c)
  t.assert.Nil(d)

  s, a, b, c, d = coroutine.resume(f, "xuxu")
  t.assert.Eq({ "xuxu" }, _G.x)
  t.assert.True(s)
  t.assert.Eq(1, a)
  t.assert.Eq(2, b)
  t.assert.Eq(3, c)
  t.assert.Nil(d)
  t.assert.Eq(coroutine.status(f), "dead")

  s, a = coroutine.resume(f, "xuxu")
  t.assert.False(s)
  t.assert.True(string.find(a, "dead"))
  t.assert.Eq(coroutine.status(f), "dead")
  _G.x = nil
end

function coroutineTests.testYieldsInTailCalls()
  local function foo(i) return coroutine.yield(i) end
  local f = coroutine.wrap(function()
    for i = 1, 10 do
      local got = foo(i)
      t.assert.Eq(_G.x, got)
    end
    return "a"
  end)
  for i = 1, 10 do
    _G.x = i
    t.assert.Eq(i, f(i))
  end
  _G.x = "xuxu"
  t.assert.Eq(f("xuxu"), "a")
  _G.x = nil
end

function coroutineTests.testRootTailCallYield()
  local f = coroutine.wrap(function(a) return coroutine.yield(a + 1) end)
  t.assert.Eq(2, f(1))
  t.assert.Eq({ "x", "y" }, { f("x", "y") })
end

function coroutineTests.testRecursive()
  local function pf(n, i)
    coroutine.yield(n)
    pf(n * i, i + 1)
  end

  local f, s = coroutine.wrap(pf), 1
  for i = 1, 10 do
    t.assert.Eq(s, f(1, 1))
    s = s * i
  end
end

function coroutineTests.testSieve()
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

  t.assert.Len(a, 22)
  t.assert.Eq(79, a[#a])
end

function coroutineTests.testCloseDead()
  local co = coroutine.create(type)
  t.assert.True(coroutine.resume(co, "testing 'coroutine.close'"))
  t.assert.Eq("dead", coroutine.status(co))
  local st, msg = coroutine.close(co)
  t.assert.True(st)
  t.assert.Nil(msg)
  st, msg = coroutine.close(co)
  t.assert.True(st)
  t.assert.Nil(msg)
end

function coroutineTests.testCloseRunning()
  t.assert.Error(function() coroutine.close(coroutine.running()) end, "running")
end

function coroutineTests.testCloseNormal()
  local main = coroutine.running()
  coroutine.wrap(function()
    t.assert.Error(function() coroutine.close(main) end, "normal")
  end)()
end

function coroutineTests.testCloseWhileClosing()
  local co
  co = coroutine.create(function()
    local x <close> = func2close(function() coroutine.close(co) end)
    coroutine.yield(20)
  end)
  local st, msg = coroutine.resume(co)
  t.assert.True(st)
  t.assert.Eq(20, msg)
  st, msg = coroutine.close(co)
  t.assert.False(st)
  t.assert.Contains(msg, "running coroutine")
end

function coroutineTests.testCloseAfterError()
  local co = coroutine.create(error)
  local st, msg = coroutine.resume(co, 100)
  t.assert.False(st)
  t.assert.Eq(100, msg)
  st, msg = coroutine.close(co)
  t.assert.False(st)
  t.assert.Eq(100, msg)
  st, msg = coroutine.close(co)
  t.assert.True(st)
  t.assert.Nil(msg)
end

function coroutineTests.testCloseRunsPendingClose()
  local X
  local co = coroutine.create(function()
    local x <close> = func2close(function(_, err)
      t.assert.Nil(err)
      X = false
    end)
    X = true
    coroutine.yield()
  end)
  coroutine.resume(co)
  t.assert.True(X)
  t.assert.True(coroutine.close(co))
  t.assert.False(X)
  t.assert.Eq("dead", coroutine.status(co))
end

function coroutineTests.testCloseErrorChaining()
  local x = 0
  local co = coroutine.create(function()
    local y <close> = func2close(function(_, err)
      t.assert.Eq(111, err)
      x = 200
      error(200)
    end)
    local x <close> = func2close(function(_, err)
      t.assert.Nil(err)
      error(111)
    end)
    coroutine.yield()
  end)
  coroutine.resume(co)
  t.assert.Eq(0, x)
  local st, msg = coroutine.close(co)
  t.assert.False(st)
  t.assert.Eq("dead", coroutine.status(co))
  t.assert.Eq(200, msg)
  t.assert.Eq(200, x)
  st, msg = coroutine.close(co)
  t.assert.True(st)
  t.assert.Nil(msg)
end

function coroutineTests.testCloseVersusPcall()
  local X = false
  local function foo()
    local x <close> = func2close(function(_, err) X = err end)
    error(43)
  end
  local co = coroutine.create(function() return pcall(foo) end)
  local st1, st2, err = coroutine.resume(co)
  t.assert.True(st1)
  t.assert.False(st2)
  t.assert.Eq(43, err)
  t.assert.Eq(43, X)
end

function coroutineTests.testRecoverFromCloseErrorsAfterYield()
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
  t.assert.True(st)
  t.assert.Eq(1, res)
  local res1, res2
  st, res1, res2 = coroutine.resume(co)
  t.assert.Eq("dead", coroutine.status(co))
  t.assert.True(st)
  t.assert.False(res1)
  t.assert.Eq(20, res2)
  t.assert.Eq({ false, 2, 10, 10 }, track)
end

function coroutineTests.testYieldAcrossGoBoundary()
  local co = coroutine.wrap(function()
    t.assert.False(pcall(table.sort, { 1, 2, 3 }, coroutine.yield))
    t.assert.True(coroutine.isyieldable())
    coroutine.yield(20)
    return 30
  end)
  t.assert.Eq(20, co())
  t.assert.Eq(30, co())
end

function coroutineTests.testYieldInsidePcall()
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
    t.assert.Eq(i, f1(i))
  end
  local r1, r2, v = f1(nil)
  t.assert.True(r1)
  t.assert.False(r2)
  t.assert.Eq((10 + 1) * 10 / 2, v[1])
end

function coroutineTests.testYieldInsideXpcallWithHandler()
  local function f(a, b)
    a = coroutine.yield(a)
    error({ a + b })
  end
  local function g(x) return x[1] * 2 end

  local co = coroutine.wrap(function() coroutine.yield(xpcall(f, g, 10, 20)) end)
  t.assert.Eq(10, co())
  local r, msg = co(100)
  t.assert.False(r)
  t.assert.Eq(240, msg)
end

function coroutineTests.testUnyieldableGoCall()
  local function f(c)
    t.assert.False(coroutine.isyieldable())
    return c .. c
  end

  local co = coroutine.wrap(function()
    t.assert.True(coroutine.isyieldable())
    local s = string.gsub("a", ".", f)
    return s
  end)
  t.assert.Eq("aa", co())
end

function coroutineTests.testErrorsInCoroutines()
  local function foo()
    coroutine.yield(3)
    error(foo)
  end
  local function goo() foo() end

  local x = coroutine.wrap(goo)
  t.assert.Eq(3, x())
  local a, b = pcall(x)
  t.assert.False(a)
  t.assert.Eq(foo, b)

  x = coroutine.create(goo)
  a, b = coroutine.resume(x)
  t.assert.True(a)
  t.assert.Eq(3, b)
  a, b = coroutine.resume(x)
  t.assert.False(a)
  t.assert.Eq(foo, b)
  t.assert.Eq("dead", coroutine.status(x))
  a, b = coroutine.resume(x)
  t.assert.False(a)
  t.assert.Contains(b, "dead")
  t.assert.Eq("dead", coroutine.status(x))
end

function coroutineTests.testYieldInRecursiveForLoops()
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
  t.assert.Eq(5 ^ 4, a)
end

function coroutineTests.testAccessLocalsOfSuspendedCoroutine()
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
  t.assert.Eq(21, f())
  t.assert.Eq(32, x()())
  t.assert.Eq(f, x())
  x = nil
  t.assert.Eq(43, f())
  t.assert.Eq(53, f())
end

function coroutineTests.testResumeItself()
  local function coFunc(current)
    t.assert.Eq(current, coroutine.running())
    t.assert.False(coroutine.resume(current))
    coroutine.yield(10, 20)
    t.assert.False(coroutine.resume(current))
    coroutine.yield(23)
    return 10
  end

  local co = coroutine.create(coFunc)
  t.assert.Eq({ true, 10, 20 }, { coroutine.resume(co, co) })
  t.assert.Eq({ true, 23 }, { coroutine.resume(co, co) })
  t.assert.Eq({ true, 10 }, { coroutine.resume(co, co) })
  t.assert.False(coroutine.resume(co, co))
  t.assert.False(coroutine.resume(co, co))
end

function coroutineTests.testResumeNonSuspended()
  local A = coroutine.running()
  local B = coroutine.create(function() return coroutine.resume(A) end)
  local st, res = coroutine.resume(B)
  t.assert.True(st)
  t.assert.False(res)

  local X = false
  A = coroutine.wrap(function()
    local _ <close> = func2close(function() X = true end)
    return pcall(A, 1)
  end)
  st, res = A()
  t.assert.False(st)
  t.assert.Contains(res, "non-suspended")
  t.assert.True(X)
end

function coroutineTests.testCloseDuringErrorReset()
  local co
  co = coroutine.wrap(function()
    local x <close> = func2close(function() return pcall(co) end)
    error(111)
  end)
  local st, errobj = pcall(co)
  t.assert.False(st)
  t.assert.Eq(111, errobj)
  st, errobj = pcall(co)
  t.assert.False(st)
  t.assert.Contains(errobj, "dead coroutine")
end

function coroutineTests.testResumeNormal()
  local co1, co2
  co1 = coroutine.create(function() return co2() end)
  co2 = coroutine.wrap(function()
    t.assert.Eq("normal", coroutine.status(co1))
    t.assert.False(coroutine.resume(co1))
    coroutine.yield(3)
  end)

  local a, b = coroutine.resume(co1)
  t.assert.True(a)
  t.assert.Eq(3, b)
  t.assert.Eq("dead", coroutine.status(co1))
end

function coroutineTests.testInfiniteRecursion()
  local a = function(a) coroutine.wrap(a)(a) end
  t.assert.False(pcall(a, a))
end

function coroutineTests.testAccessLocalsOfErroneousCoroutine()
  local F
  local x = coroutine.create(function()
    local a = 10
    F = function()
      a = a + 1
      return a
    end
    error("x")
  end)

  t.assert.False(coroutine.resume(x))
  -- overwrite previous position of local `a'
  t.assert.False(coroutine.resume(x, 1, 1, 1, 1, 1, 1, 1))
  t.assert.Eq(11, F())
  t.assert.Eq(12, F())
end

function coroutineTests.testNestedPcalls()
  local co = coroutine.wrap(function()
    local a = { pcall(pcall, pcall, pcall, pcall, pcall, pcall, pcall, error, "hi") }
    return pcall(assert, table.unpack(a))
  end)
  local a = { co() }
  t.assert.Eq("hi", a[10])
end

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
      t.assert.Nil(expected[i], "missing yield")
      return res
    end
    t.assert.Eq(expected[i], stat)
    i = i + 1
  end
end

function coroutineTests.testYieldInsideComparisonMetamethods()
  local a, b = new(10), new(12)
  t.assert.Eq(
    "<",
    run(function()
      if a >= b then
        return ">="
      else
        return "<"
      end
    end, { "le", "sub" })
  )
  t.assert.Eq(
    "<=",
    run(function()
      if a <= b then
        return "<="
      else
        return ">"
      end
    end, { "le", "sub" })
  )
  t.assert.Eq(
    "~=",
    run(function()
      if a == b then
        return "=="
      else
        return "~="
      end
    end, { "eq" })
  )
end

function coroutineTests.testYieldInsideArithMetamethods()
  local a, b = new(10), new(12)
  t.assert.Eq(2, run(function() return a & b + a end, { "add", "band" }))

  t.assert.Eq(11, run(function() return 1 + a end, { "add" }))
  t.assert.Eq(-15, run(function() return a - 25 end, { "sub" }))
  t.assert.Eq(20, run(function() return 2 * a end, { "mul" }))
  t.assert.Eq(100, run(function() return a ^ 2 end, { "pow" }))
  t.assert.Eq(5, run(function() return a / 2 end, { "div" }))
  t.assert.Eq(4, run(function() return a % 6 end, { "mod" }))
  t.assert.Eq(3, run(function() return a // 3 end, { "idiv" }))
  t.assert.Eq(-10, run(function() return -a end, { "unm" }))

  t.assert.Eq(22, run(function() return a + b end, { "add" }))
  t.assert.Eq(-2, run(function() return a - b end, { "sub" }))
  t.assert.Eq(120, run(function() return a * b end, { "mul" }))
  t.assert.Eq(10 ^ 12, run(function() return a ^ b end, { "pow" }))
  t.assert.Eq(10 / 12, run(function() return a / b end, { "div" }))
  t.assert.Eq(10, run(function() return a % b end, { "mod" }))
  t.assert.Eq(0, run(function() return a // b end, { "idiv" }))

  -- larger constants to use the 'K' opcodes
  local a1000 = new(1000)
  t.assert.Eq(2000, run(function() return a1000 + 1000 end, { "add" }))
  t.assert.Eq(-24000, run(function() return a1000 - 25000 end, { "sub" }))
  t.assert.Eq(20000, run(function() return 2000 * a end, { "mul" }))
  t.assert.Eq(1, run(function() return a1000 / 1000 end, { "div" }))
  t.assert.Eq(400, run(function() return a1000 % 600 end, { "mod" }))
  t.assert.Eq(2, run(function() return a1000 // 500 end, { "idiv" }))
end

function coroutineTests.testYieldInsideBitwiseMetamethods()
  local a, b = new(10), new(12)
  t.assert.Eq(~10 & 12, run(function() return ~a & b end, { "bnot", "band" }))
  t.assert.Eq(10 | 12, run(function() return a | b end, { "bor" }))
  t.assert.Eq(10 ~ 12, run(function() return a ~ b end, { "bxor" }))
  t.assert.Eq(10 << 12, run(function() return a << b end, { "shl" }))
  t.assert.Eq(10 >> 12, run(function() return a >> b end, { "shr" }))

  t.assert.Eq(10 & 12, run(function() return 10 & b end, { "band" }))
  t.assert.Eq(10 | 2, run(function() return a | 2 end, { "bor" }))
  t.assert.Eq(10 ~ 2, run(function() return a ~ 2 end, { "bxor" }))
  t.assert.Eq(10 >> 2, run(function() return a >> 2 end, { "shr" }))
  t.assert.Eq(1 >> 10, run(function() return 1 >> a end, { "shr" }))
  t.assert.Eq(10 << 2, run(function() return a << 2 end, { "shl" }))
  t.assert.Eq(1 << 10, run(function() return 1 << a end, { "shl" }))
  t.assert.Eq(2 ~ 10, run(function() return 2 ~ a end, { "bxor" }))
end

function coroutineTests.testYieldInsideConcatMetamethod()
  local a, b, c = new(10), new(12), new("hello")
  t.assert.Eq("1012", run(function() return a .. b end, { "concat" }))
  t.assert.Eq("1012hello10", run(function() return a .. b .. c .. a end, { "concat", "concat", "concat" }))
  t.assert.Eq(
    "ab10chello12x",
    run(function() return "a" .. "b" .. a .. "c" .. c .. b .. "x" end, { "concat", "concat", "concat" })
  )
end

-- Every mix of strings, numbers and objects with __concat in chains of 2 to 5
-- operands must give the same result and metamethod calls when evaluated directly,
-- inside a coroutine that yields in every __concat, and by a right fold model of
-- Lua's right associative '..'.
function coroutineTests.testConcatMatchesReferenceModel()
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
      t.assert.Eq(expected, repr(chunk(table.unpack(vals, 1, n))), "direct " .. label)
      t.assert.Eq(expectedCalls, calls, "direct calls " .. label)

      calls = {}
      local co = coroutine.wrap(function() return "done", chunk(table.unpack(vals, 1, n)) end)
      local yields, status, result = -1, nil, nil
      repeat
        status, result = co()
        yields = yields + 1
      until status == "done"
      t.assert.Eq(expected, repr(result), "coroutine " .. label)
      t.assert.Eq(expectedCalls, calls, "coroutine calls " .. label)
      t.assert.Eq(#calls, yields, "yields " .. label)
      checked = checked + 1
    end
  end
  t.assert.Eq(16 + 64 + 256 + 1024, checked)
end

function coroutineTests.testConcatYieldKeepsLiveRegisters()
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
  t.assert.Eq({ "ab", "abO-Ob", "ba", "a", "b" }, { co() })
end

function coroutineTests.testConcatErrorAfterYield()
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
  t.assert.Eq(1, co())
  t.assert.Eq({ false, "bad concat", "ab1" }, { co() })
end

function coroutineTests.testErrorFinishingInstructionAfterYieldIsCatchable()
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
  t.assert.False(ok)
  t.assert.Contains(err, "attempt to concatenate a table value")
  t.assert.Eq("still running", after)
end

function coroutineTests.testYieldInsideLenMetamethod()
  local a = new(10)
  t.assert.Eq(43, run(function() return #a + 1 end, { "len" }))
end

function coroutineTests.testYieldInsideMixedComparisons()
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
    t.assert.True(a1 < a2)
    t.assert.True(a1 <= a2)
    t.assert.True(1 < a2)
    t.assert.True(1 <= a2)
    t.assert.True(2 > a1)
    t.assert.True(2 >= a2)
    return true
  end)
  local res
  repeat
    res = co()
  until res ~= 10
  t.assert.True(res)
end

function coroutineTests.testYieldInsideIndexMetamethods()
  local a = new(10)
  t.assert.Eq(
    print,
    run(function()
      a.BB = print
      return a.BB
    end, { "nidx", "idx" })
  )
end

function coroutineTests.testYieldInsideMethodCall()
  local obj = new(10)
  obj.k.get = function(self) return self.x end
  t.assert.Eq(10, run(function() return obj:get() end, { "idx" }))
end

function coroutineTests.testYieldInsideEnvMetamethods()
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
  t.assert.Eq(11, run(f, { "idx", "nidx", "idx" }))
  t.assert.Eq(11, g.k.AAA)
end

function coroutineTests.testYieldInsideForIterator()
  local f = function(s, i)
    if i % 2 == 0 then coroutine.yield(nil, "for") end
    if i < s then return i + 1 end
  end

  t.assert.Eq(
    10,
    run(function()
      local s = 0
      for i in f, 4, 0 do
        s = s + i
      end
      return s
    end, { "for", "for", "for" })
  )
end

function coroutineTests.testErrorAfterYieldInsidePcall()
  local co = coroutine.wrap(function()
    local ok, err = pcall(function()
      coroutine.yield(1)
      error("boom")
    end)
    return ok, err
  end)
  t.assert.Eq(1, co())
  local ok, err = co()
  t.assert.False(ok)
  t.assert.Contains(err, "boom")
end

function coroutineTests.testErrorAfterYieldInsideMetamethod()
  local obj = setmetatable({}, {
    __add = function()
      coroutine.yield(1)
      error("bad add")
    end,
  })
  local co = coroutine.create(function() return obj + 1 end)
  t.assert.Eq({ true, 1 }, { coroutine.resume(co) })
  local ok, err = coroutine.resume(co)
  t.assert.False(ok)
  t.assert.Contains(err, "bad add")
  t.assert.Eq("dead", coroutine.status(co))
end

function coroutineTests.testPcallVarargs()
  t.assert.Eq({ true, 1, 2, 2, 3 }, { pcall(function(a, ...) return a, select("#", ...), ... end, 1, 2, 3) })
  t.assert.Eq({ true }, { pcall(function(a, b) return a, b end) })
end

return coroutineTests
