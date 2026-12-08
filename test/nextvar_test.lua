local t = require("internal.runtime.lib.test")
local nextvarTests = {}

local function countentries(tbl)
  local e = 0
  for _ in pairs(tbl) do
    e = e + 1
  end
  return e
end

function nextvarTests.testLengthAfterHashReuse()
  local a = {}
  for i = 1, 100 do
    a[i .. "+"] = true
  end
  for i = 1, 100 do
    a[i .. "+"] = nil
  end
  for i = 1, 100 do
    a[i] = true
    t.assert.Eq(i, #a)
  end
end

function nextvarTests.testSparseArrayAfterDeletes()
  local a = {}
  for i = 1, 100 do
    a[i] = i
  end
  for i = 5, 95 do
    a[i] = nil
  end
  a[129] = 1
  for i = 1, 4 do
    t.assert.Eq(i, a[i])
  end
  for i = 5, 95 do
    t.assert.Nil(a[i])
  end
  for i = 96, 100 do
    t.assert.Eq(i, a[i])
  end
  t.assert.Eq(1, a[129])
end

function nextvarTests.testTableCreate()
  local a = table.create(1000)
  a.x = 10
  t.assert.Eq(10, a.x)

  local N = 100
  local b = table.create(N)
  for i = 1, N do
    b[#b + 1] = true
    t.assert.Eq(i, #b)
  end
end

function nextvarTests.testIpairs()
  local x = 0
  for k, v in ipairs({ 10, 20, 30, x = 12 }) do
    x = x + 1
    t.assert.Eq(x, k)
    t.assert.Eq(x * 10, v)
  end

  for _ in ipairs({ x = 12, y = 24 }) do
    t.fail("ipairs over hash only table")
  end

  x = false
  local i = 0
  for _, v in ipairs({ true, false, true, false }) do
    i = i + 1
    x = not x
    t.assert.Eq(x, v)
  end
  t.assert.Eq(4, i)

  t.assert.Eq("function", type(ipairs({})))
  t.assert.Eq(ipairs({}), ipairs({}))
end

function nextvarTests.testIpairsWrapsAround()
  local f = ipairs({})
  local k, v = f({ [math.mininteger] = 10 }, math.maxinteger)
  t.assert.Eq(math.mininteger, k)
  t.assert.Eq(10, v)
  k, v = f({ [math.mininteger] = 10 }, k)
  t.assert.Nil(k)
end

function nextvarTests.testAlternateInsertDelete()
  local a = {}
  for i = 1, 2 ^ 11 - 1 do
    a[i .. ""] = true
  end
  for i = 1, 1e5 do
    local key = i .. "."
    a[key] = true
    a[key] = nil
  end
  t.assert.Eq(2 ^ 11 - 1, countentries(a))
end

function nextvarTests.testLengthWithNils()
  t.assert.Eq(0, #{})
  t.assert.Eq(0, #{ nil })
  t.assert.Eq(0, #{ nil, nil })
  t.assert.Eq(0, #{ nil, nil, nil })
  t.assert.Eq(0, #{ nil, nil, nil, nil })
  t.assert.Eq(3, #{ 1, 2, 3, nil, nil })
end

function nextvarTests.testLengthIsABorder()
  local N = 130
  for _ = 1, 1e3 do
    local a = table.create(math.random(N))
    for _ = 1, math.random(N) do
      a[math.random(N)] = true
    end
    t.assert.True(#a == 0 or a[#a] and not a[#a + 1])
  end
end

function nextvarTests.testNextOverGlobals()
  t.assert.Eq(next({}), next({}))
  local nofind = {}
  local function find(name)
    local n, v
    while 1 do
      n, v = next(_G, n)
      if not n then return nofind end
      t.assert.NotNil(_G[n])
      if n == name then return v end
    end
  end
  local function find1(name)
    for n, v in pairs(_G) do
      if n == name then return v end
    end
    return nil
  end
  t.assert.Eq(print, find("print"))
  t.assert.Eq(print, find1("print"))
  t.assert.Eq(assert, find1("assert"))
  t.assert.Eq(nofind, find("return"))
  t.assert.Nil(find1("return"))
  _G.xxx = 1
  t.assert.Eq(1, find("xxx"))
  _G.xxx = nil
end

function nextvarTests.testNextAndPairsErrors()
  t.assert.Error(function() next({ 10, 20 }, 3) end, "invalid key")
  t.assert.Error(function() pairs() end, "bad argument")
  t.assert.Error(function() ipairs() end, "bad argument")
end

function nextvarTests.testPairsCount()
  local a = {}
  for i = 0, 10000 do
    if math.fmod(i, 10) ~= 0 then a["x" .. i] = i end
  end
  local n = 0
  for i, v in pairs(a) do
    n = n + 1
    t.assert.True(i and v and a[i] == v)
  end
  t.assert.Eq(9000, n)
end

function nextvarTests.testNextVisitsEveryKey()
  local function checknext(a)
    local b = {}
    local k, v = next(a)
    while k do
      b[k] = v
      k, v = next(a, k)
    end
    t.assert.Eq(a, b)
  end
  checknext({ 1, x = 1, y = 2, z = 3 })
  checknext({ 1, 2, x = 1, y = 2, z = 3 })
  checknext({ 1, 2, 3, x = 1, y = 2, z = 3 })
  checknext({ 1, 2, 3, 4, x = 1, y = 2, z = 3 })
  checknext({ 1, 2, 3, 4, 5, x = 1, y = 2, z = 3 })
end

function nextvarTests.testLengthOfBuiltTables()
  t.assert.Eq(0, #{})
  t.assert.Eq(0, #{ [-1] = 2 })
  for i = 0, 40 do
    local a = {}
    for j = 1, i do
      a[j] = j
    end
    t.assert.Eq(i, #a)
  end
end

function nextvarTests.testMaxn()
  local function maxn(tbl)
    local max = 0
    for k in pairs(tbl) do
      max = (type(k) == "number") and math.max(max, k) or max
    end
    return max
  end
  t.assert.Eq(0, maxn({}))
  t.assert.Eq(0, maxn({ ["1000"] = true }))
  t.assert.Eq(24.5, maxn({ ["1000"] = true, [24.5] = 3 }))
  t.assert.Eq(1000, maxn({ [1000] = true }))
  t.assert.Eq(100 * math.pi, maxn({ [10] = true, [100 * math.pi] = print }))
end

function nextvarTests.testPowersOfTwoKeys()
  local a = {}
  for i = 0, 50 do
    a[2 ^ i] = true
  end
  t.assert.True(a[#a])
end

function nextvarTests.testNextWithAllKindsOfKeys()
  local a = {
    [1] = 1,
    [1.1] = 2,
    ["x"] = 3,
    [string.rep("x", 1000)] = 4,
    [print] = 5,
    [countentries] = 6,
    [coroutine.running()] = 7,
    [true] = 8,
    [io.stdin] = 9,
    [{}] = 10,
  }
  local b = {}
  for i = 1, 10 do
    b[i] = true
  end
  for _, v in pairs(a) do
    t.assert.True(b[v])
    b[v] = nil
  end
  t.assert.Nil(next(b))
end

function nextvarTests.testErasingDuringTraversal()
  local tbl = { [{ 1 }] = 1, [{ 2 }] = 2, [string.rep("x ", 4)] = 3, [100.3] = 4, [4] = 5 }
  local n = 0
  for k, v in pairs(tbl) do
    n = n + 1
    t.assert.Eq(v, tbl[k])
    tbl[k] = nil
    t.assert.Nil(tbl[k])
  end
  t.assert.Eq(5, n)
end

function nextvarTests.testNextAfterDeletingInCoroutine()
  local co = coroutine.wrap(function(tbl)
    for k, v in pairs(tbl) do
      local k1 = next(tbl) -- all previous keys were deleted
      t.assert.Eq(k, k1)
      tbl[k] = nil
      local expected = (type(k) == "table" and k[1] or type(k) == "function" and k() or string.sub(k, 1, 1))
      t.assert.Eq(expected, v)
      coroutine.yield(v)
    end
  end)
  local tbl = {}
  tbl[{ 1 }] = 1
  tbl[{ 2 }] = 2
  tbl[string.rep("a", 50)] = "a"
  tbl[string.rep("b", 50)] = "b"
  tbl[{ 3 }] = 3
  tbl[string.rep("c", 10)] = "c"
  tbl[function() return 10 end] = 10
  local count = 7
  while co(tbl) do
    count = count - 1
  end
  t.assert.Eq(0, count)
  t.assert.Nil(next(tbl))
end

local function insertRemove(a)
  t.assert.False(pcall(table.insert, a, 2, 20))
  table.insert(a, 10)
  table.insert(a, 2, 20)
  table.insert(a, 1, -1)
  table.insert(a, 40)
  table.insert(a, #a + 1, 50)
  table.insert(a, 2, -2)
  t.assert.NotNil(a[2])
  t.assert.Nil(a["2"])
  t.assert.False(pcall(table.insert, a, 0, 20))
  t.assert.False(pcall(table.insert, a, #a + 2, 20))
  t.assert.Eq(-1, table.remove(a, 1))
  t.assert.Eq(-2, table.remove(a, 1))
  t.assert.Eq(10, table.remove(a, 1))
  t.assert.Eq(20, table.remove(a, 1))
  t.assert.Eq(40, table.remove(a, 1))
  t.assert.Eq(50, table.remove(a, 1))
  t.assert.Nil(table.remove(a, 1))
  t.assert.Nil(table.remove(a))
  t.assert.Nil(table.remove(a, #a))
end

function nextvarTests.testInsertAndRemove()
  local a = { n = 0, [-7] = "ban" }
  insertRemove(a)
  t.assert.Eq(0, a.n)
  t.assert.Eq("ban", a[-7])

  a = { [-7] = "ban" }
  insertRemove(a)
  t.assert.Nil(a.n)
  t.assert.Eq(0, #a)
  t.assert.Eq("ban", a[-7])

  a = { [-1] = "ban" }
  insertRemove(a)
  t.assert.Eq(0, #a)
  t.assert.Nil(table.remove(a))
  t.assert.Eq("ban", a[-1])

  a = { [0] = "ban" }
  t.assert.Eq(0, #a)
  t.assert.Eq("ban", table.remove(a))
  t.assert.Nil(a[0])
end

function nextvarTests.testInsertAtFrontRemoveAtEnd()
  local a = {}
  table.insert(a, 1, 10)
  table.insert(a, 1, 20)
  table.insert(a, 1, -1)
  t.assert.Eq(10, table.remove(a))
  t.assert.Eq(20, table.remove(a))
  t.assert.Eq(-1, table.remove(a))
  t.assert.Nil(table.remove(a))

  a = { "c", "d" }
  table.insert(a, 3, "a")
  table.insert(a, "b")
  t.assert.Eq("c", table.remove(a, 1))
  t.assert.Eq("d", table.remove(a, 1))
  t.assert.Eq("a", table.remove(a, 1))
  t.assert.Eq("b", table.remove(a, 1))
  t.assert.Nil(table.remove(a, 1))
  t.assert.Eq(0, #a)
  t.assert.Nil(a.n)

  a = { 10, 20, 30, 40 }
  t.assert.Nil(table.remove(a, #a + 1))
  t.assert.False(pcall(table.remove, a, 0))
  t.assert.Eq(40, a[#a])
  t.assert.Eq(40, table.remove(a, #a))
  t.assert.Eq(30, a[#a])
  t.assert.Eq(20, table.remove(a, 2))
  t.assert.Eq(30, a[#a])
  t.assert.Eq(2, #a)
end

function nextvarTests.testTableLibraryWithMetamethods()
  local function check(proxy, tbl)
    for i = 1, 10 do
      table.insert(proxy, 1, i)
    end
    t.assert.Eq(10, #proxy)
    t.assert.Eq(10, #tbl)
    t.assert.NotNil(proxy[1])
    for i = 1, 10 do
      t.assert.Eq(11 - i, tbl[i])
    end
    table.sort(proxy)
    for i = 1, 10 do
      t.assert.Eq(i, tbl[i])
      t.assert.Eq(i, proxy[i])
    end
    t.assert.Eq("1,2,3,4,5,6,7,8,9,10", table.concat(proxy, ","))
    for i = 1, 8 do
      t.assert.Eq(i, table.remove(proxy, 1))
    end
    t.assert.Eq(2, #proxy)
    t.assert.Eq(2, #tbl)
    t.assert.Eq({ 9, 10 }, { table.unpack(proxy) })
  end

  local tbl = {}
  local proxy = setmetatable({}, {
    __len = function() return #tbl end,
    __index = tbl,
    __newindex = tbl,
  })
  check(proxy, tbl)

  local count = 0
  tbl = setmetatable({}, {
    __newindex = function(self, k, v)
      count = count + 1
      rawset(self, k, v)
    end,
  })
  check(tbl, tbl)
  t.assert.Eq(10, count)

  tbl = setmetatable({}, {
    __index = function(_, k) return k + 1 end,
    __len = function() return 5 end,
  })
  t.assert.Eq("2;3;4;5;6", table.concat(tbl, ";"))
end

function nextvarTests.testInsertLengthWrapsAround()
  local tbl = setmetatable({}, { __len = function() return math.maxinteger end })
  table.insert(tbl, 20)
  local k, v = next(tbl)
  t.assert.Eq(math.mininteger, k)
  t.assert.Eq(20, v)
end

function nextvarTests.testNextAfterShiftingKeys()
  local a = {}
  for i = 1, 1000 do
    a[i] = i
    a[i - 1] = nil
  end
  t.assert.Eq(1000, next(a, nil))
  t.assert.Nil(next(a, 1000))
  t.assert.Nil(next({}))
  t.assert.Nil(next({}, nil))
end

function nextvarTests.testEmptyLoops()
  for _ in pairs({}) do
    t.fail("not here")
  end
  for _ = 1, 0 do
    t.fail("not here")
  end
  for _ = 0, 1, -1 do
    t.fail("not here")
  end
  local a
  for _ = 1, 1 do
    t.assert.Nil(a)
    a = 1
  end
  t.assert.NotNil(a)
  a = nil
  for _ = 1, 1, -1 do
    t.assert.Nil(a)
    a = 1
  end
  t.assert.NotNil(a)
end

local function count(from, to, step)
  local a = 0
  for _ = from, to, step do
    a = a + 1
  end
  return a
end

function nextvarTests.testFloatsInNumericFor()
  t.assert.Eq(1, count(1, 1, 1))
  t.assert.Eq(1, count(10000, 1e4, -1))
  t.assert.Eq(0, count(1, 0.99999, 1))
  t.assert.Eq(0, count(9999, 1e4, -1))
  t.assert.Eq(1, count(1, 0.99999, -1))
  t.assert.Eq(10, count(0, 0.999999999, 0.1))
  t.assert.Eq(1, count(1.0, 1, 1))
  t.assert.Eq(1, count(-1.5, -1.5, 1))
  t.assert.Eq(1, count(1e6, 1e6, -1))
  t.assert.Eq(0, count(1.0, 0.99999, 1))
  t.assert.Eq(0, count(99999, 1e5, -1.0))
  t.assert.Eq(1, count(1.0, 0.99999, -1))
end

function nextvarTests.testForControlVariableIsConst()
  local st, msg = load("for i = 1, 10 do i = 10 end")
  t.assert.Nil(st)
  t.assert.Contains(msg, "assign to const variable 'i'")
  st, msg = load("for v, k in pairs{} do v = 10 end")
  t.assert.Nil(st)
  t.assert.Contains(msg, "assign to const variable 'v'")
end

function nextvarTests.testForStringConversion() t.assert.Eq(5, count("10", "1", "-2")) end

function nextvarTests.testForLoopTypes()
  local function types(from, to, step)
    local seen = {}
    for i = from, to, step do
      seen[#seen + 1] = math.type(i)
    end
    return seen
  end
  local function all(kind, n)
    local r = {}
    for i = 1, n do
      r[i] = kind
    end
    return r
  end
  local m = math.maxinteger
  t.assert.Eq(all("float", 10), types(1.0, 10, 1))
  t.assert.Eq(all("float", 10), types(-1, -10, -1.0))
  t.assert.Eq(all("integer", 11), types(m, m - 10, -1))
  t.assert.Eq(all("integer", 10), types(1, 10.9, 1))
  t.assert.Eq(all("integer", 10), types(10, 0.001, -1))
  t.assert.Eq(all("integer", 10), types(1, "10.8", 1))
  t.assert.Eq(all("integer", 6), types(9, "3.4", -1))
  t.assert.Eq(all("integer", 4), types(0, " -3.4  ", -1))
  t.assert.Eq(all("integer", 2), types(100, "96.3", -2))

  local c = 0
  for i = 1, math.huge do
    if i > 10 then break end
    t.assert.Eq("integer", math.type(i))
    c = c + 1
  end
  t.assert.Eq(10, c)

  c = 0
  for i = -1, -math.huge, -1 do
    if i < -10 then break end
    t.assert.Eq("integer", math.type(i))
    c = c + 1
  end
  t.assert.Eq(10, c)

  t.assert.Eq(0, count(math.mininteger, -10e100, 1))
  t.assert.Eq(0, count(math.maxinteger, 10e100, -1))
end

function nextvarTests.testNumericForOverflowCases()
  local function checkfor(from, to, step, expected)
    local seen = {}
    for i = from, to, step do
      seen[#seen + 1] = i
    end
    t.assert.Eq(expected, seen)
  end
  local maxi = math.maxinteger
  local mini = math.mininteger
  checkfor(mini, maxi, maxi, { mini, -1, maxi - 1 })
  checkfor(mini, math.huge, maxi, { mini, -1, maxi - 1 })
  checkfor(maxi, mini, mini, { maxi, -1 })
  checkfor(maxi, mini, -maxi, { maxi, 0, -maxi })
  checkfor(maxi, -math.huge, mini, { maxi, -1 })
  checkfor(maxi, mini, 1, {})
  checkfor(mini, maxi, -1, {})
  checkfor(maxi - 6, maxi, 3, { maxi - 6, maxi - 3, maxi })
  checkfor(mini + 4, mini, -2, { mini + 4, mini + 2, mini })

  local step = maxi // 10
  local c = mini
  for i = mini, maxi, step do
    t.assert.Eq(c, i)
    c = c + step
  end
  c = maxi
  for i = maxi, mini, -step do
    t.assert.Eq(c, i)
    c = c - step
  end

  checkfor(maxi, maxi, maxi, { maxi })
  checkfor(maxi, maxi, mini, { maxi })
  checkfor(mini, mini, maxi, { mini })
  checkfor(mini, mini, mini, { mini })
end

function nextvarTests.testForStepZero()
  t.assert.Error(function()
    for _ = 1, 10, 0 do
    end
  end, "'for' step is zero")
  t.assert.Error(function()
    for _ = 1, -10, 0 do
    end
  end, "'for' step is zero")
  t.assert.Error(function()
    for _ = 1.0, -10, 0.0 do
    end
  end, "'for' step is zero")
end

function nextvarTests.testGenericForArguments()
  local function f(n, p)
    local tbl = {}
    for i = 1, p do
      tbl[i] = i * 10
    end
    return function(_, n, ...)
      t.assert.Eq(0, select("#", ...))
      if n > 0 then
        n = n - 1
        return n, table.unpack(tbl)
      end
    end,
      nil,
      n
  end
  local x = 0
  for _, a, b, c, d in f(5, 3) do
    x = x + 1
    t.assert.Eq({ 10, 20, 30 }, { a, b, c, d })
  end
  t.assert.Eq(5, x)
end

function nextvarTests.testPairsMetamethod()
  local a = {}
  local x, y, z = pairs(a)
  t.assert.Eq("function", type(x))
  t.assert.Eq(a, y)
  t.assert.Nil(z)

  local function foo(e, i)
    t.assert.Eq(a, e)
    if i <= 10 then return i + 1, i + 2 end
  end
  setmetatable(a, { __pairs = function(x) return foo, x, 0 end })
  local i = 0
  for k, v in pairs(a) do
    i = i + 1
    t.assert.Eq(i, k)
    t.assert.Eq(k + 1, v)
  end
  t.assert.Eq(11, i)
end

function nextvarTests.testIpairsUsesIndex()
  local a = setmetatable({ n = 10 }, {
    __index = function(tbl, k)
      if k <= tbl.n then return k * 10 end
    end,
  })
  local i = 0
  for k, v in ipairs(a) do
    i = i + 1
    t.assert.Eq(i, k)
    t.assert.Eq(i * 10, v)
  end
  t.assert.Eq(a.n, i)
end

function nextvarTests.testYieldInsidePairsMetamethod()
  local tbl = setmetatable({ 10, 20, 30 }, {
    __pairs = function(tbl)
      local inc = coroutine.yield()
      return function(tb, i)
        if i > 1 then return i - inc, tb[i - inc] end
      end, tbl, #tbl + 1
    end,
  })
  local res = {}
  local co = coroutine.wrap(function()
    for _, p in pairs(tbl) do
      res[#res + 1] = p
    end
  end)
  co()
  co(1)
  t.assert.Eq({ 30, 20, 10 }, res)
end

return nextvarTests
