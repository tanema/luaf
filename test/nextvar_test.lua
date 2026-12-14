describe("nextvar", function()
  local function countentries(tbl)
    local e = 0
    for _ in pairs(tbl) do
      e = e + 1
    end
    return e
  end

  it("length after hash reuse", function()
    local a = {}
    for i = 1, 100 do
      a[i .. "+"] = true
    end
    for i = 1, 100 do
      a[i .. "+"] = nil
    end
    for i = 1, 100 do
      a[i] = true
      assert.Eq(i, #a)
    end
  end)

  it("sparse array after deletes", function()
    local a = {}
    for i = 1, 100 do
      a[i] = i
    end
    for i = 5, 95 do
      a[i] = nil
    end
    a[129] = 1
    for i = 1, 4 do
      assert.Eq(i, a[i])
    end
    for i = 5, 95 do
      assert.Nil(a[i])
    end
    for i = 96, 100 do
      assert.Eq(i, a[i])
    end
    assert.Eq(1, a[129])
  end)

  it("table create", function()
    local a = table.create(1000)
    a.x = 10
    assert.Eq(10, a.x)

    local N = 100
    local b = table.create(N)
    for i = 1, N do
      b[#b + 1] = true
      assert.Eq(i, #b)
    end
  end)

  it("ipairs", function()
    local x = 0
    for k, v in ipairs({ 10, 20, 30, x = 12 }) do
      x = x + 1
      assert.Eq(x, k)
      assert.Eq(x * 10, v)
    end

    for _ in ipairs({ x = 12, y = 24 }) do
      fail("ipairs over hash only table")
    end

    x = false
    local i = 0
    for _, v in ipairs({ true, false, true, false }) do
      i = i + 1
      x = not x
      assert.Eq(x, v)
    end
    assert.Eq(4, i)

    assert.Eq("function", type(ipairs({})))
    assert.Eq(ipairs({}), ipairs({}))
  end)

  it("ipairs wraps around", function()
    local f = ipairs({})
    local k, v = f({ [math.mininteger] = 10 }, math.maxinteger)
    assert.Eq(math.mininteger, k)
    assert.Eq(10, v)
    k, v = f({ [math.mininteger] = 10 }, k)
    assert.Nil(k)
  end)

  it("alternate insert delete", function()
    local a = {}
    for i = 1, 2 ^ 11 - 1 do
      a[i .. ""] = true
    end
    for i = 1, 1e5 do
      local key = i .. "."
      a[key] = true
      a[key] = nil
    end
    assert.Eq(2 ^ 11 - 1, countentries(a))
  end)

  it("length with nils", function()
    assert.Eq(0, #{})
    assert.Eq(0, #{ nil })
    assert.Eq(0, #{ nil, nil })
    assert.Eq(0, #{ nil, nil, nil })
    assert.Eq(0, #{ nil, nil, nil, nil })
    assert.Eq(3, #{ 1, 2, 3, nil, nil })
  end)

  it("length is a border", function()
    local N = 130
    for _ = 1, 1e3 do
      local a = table.create(math.random(N))
      for _ = 1, math.random(N) do
        a[math.random(N)] = true
      end
      assert.True(#a == 0 or a[#a] and not a[#a + 1])
    end
  end)

  it("next over globals", function()
    assert.Eq(next({}), next({}))
    local nofind = {}
    local function find(name)
      local n, v
      while 1 do
        n, v = next(_G, n)
        if not n then return nofind end
        assert.NotNil(_G[n])
        if n == name then return v end
      end
    end
    local function find1(name)
      for n, v in pairs(_G) do
        if n == name then return v end
      end
      return nil
    end
    assert.Eq(print, find("print"))
    assert.Eq(print, find1("print"))
    assert.Eq(assert, find1("assert"))
    assert.Eq(nofind, find("return"))
    assert.Nil(find1("return"))
    _G.xxx = 1
    assert.Eq(1, find("xxx"))
    _G.xxx = nil
  end)

  it("next and pairs errors", function()
    assert.Error(function() next({ 10, 20 }, 3) end, "invalid key")
    assert.Error(function() pairs() end, "bad argument")
    assert.Error(function() ipairs() end, "bad argument")
  end)

  it("pairs count", function()
    local a = {}
    for i = 0, 10000 do
      if math.fmod(i, 10) ~= 0 then a["x" .. i] = i end
    end
    local n = 0
    for i, v in pairs(a) do
      n = n + 1
      assert.True(i and v and a[i] == v)
    end
    assert.Eq(9000, n)
  end)

  it("next visits every key", function()
    local function checknext(a)
      local b = {}
      local k, v = next(a)
      while k do
        b[k] = v
        k, v = next(a, k)
      end
      assert.Eq(a, b)
    end
    checknext({ 1, x = 1, y = 2, z = 3 })
    checknext({ 1, 2, x = 1, y = 2, z = 3 })
    checknext({ 1, 2, 3, x = 1, y = 2, z = 3 })
    checknext({ 1, 2, 3, 4, x = 1, y = 2, z = 3 })
    checknext({ 1, 2, 3, 4, 5, x = 1, y = 2, z = 3 })
  end)

  it("length of built tables", function()
    assert.Eq(0, #{})
    assert.Eq(0, #{ [-1] = 2 })
    for i = 0, 40 do
      local a = {}
      for j = 1, i do
        a[j] = j
      end
      assert.Eq(i, #a)
    end
  end)

  it("maxn", function()
    local function maxn(tbl)
      local max = 0
      for k in pairs(tbl) do
        max = (type(k) == "number") and math.max(max, k) or max
      end
      return max
    end
    assert.Eq(0, maxn({}))
    assert.Eq(0, maxn({ ["1000"] = true }))
    assert.Eq(24.5, maxn({ ["1000"] = true, [24.5] = 3 }))
    assert.Eq(1000, maxn({ [1000] = true }))
    assert.Eq(100 * math.pi, maxn({ [10] = true, [100 * math.pi] = print }))
  end)

  it("powers of two keys", function()
    local a = {}
    for i = 0, 50 do
      a[2 ^ i] = true
    end
    assert.True(a[#a])
  end)

  it("next with all kinds of keys", function()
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
      assert.True(b[v])
      b[v] = nil
    end
    assert.Nil(next(b))
  end)

  it("erasing during traversal", function()
    local tbl = { [{ 1 }] = 1, [{ 2 }] = 2, [string.rep("x ", 4)] = 3, [100.3] = 4, [4] = 5 }
    local n = 0
    for k, v in pairs(tbl) do
      n = n + 1
      assert.Eq(v, tbl[k])
      tbl[k] = nil
      assert.Nil(tbl[k])
    end
    assert.Eq(5, n)
  end)

  it("next after deleting in coroutine", function()
    local co = coroutine.wrap(function(tbl)
      for k, v in pairs(tbl) do
        local k1 = next(tbl) -- all previous keys were deleted
        assert.Eq(k, k1)
        tbl[k] = nil
        local expected = (type(k) == "table" and k[1] or type(k) == "function" and k() or string.sub(k, 1, 1))
        assert.Eq(expected, v)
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
    assert.Eq(0, count)
    assert.Nil(next(tbl))
  end)

  local function insertRemove(a)
    assert.False(pcall(table.insert, a, 2, 20))
    table.insert(a, 10)
    table.insert(a, 2, 20)
    table.insert(a, 1, -1)
    table.insert(a, 40)
    table.insert(a, #a + 1, 50)
    table.insert(a, 2, -2)
    assert.NotNil(a[2])
    assert.Nil(a["2"])
    assert.False(pcall(table.insert, a, 0, 20))
    assert.False(pcall(table.insert, a, #a + 2, 20))
    assert.Eq(-1, table.remove(a, 1))
    assert.Eq(-2, table.remove(a, 1))
    assert.Eq(10, table.remove(a, 1))
    assert.Eq(20, table.remove(a, 1))
    assert.Eq(40, table.remove(a, 1))
    assert.Eq(50, table.remove(a, 1))
    assert.Nil(table.remove(a, 1))
    assert.Nil(table.remove(a))
    assert.Nil(table.remove(a, #a))
  end

  it("insert and remove", function()
    local a = { n = 0, [-7] = "ban" }
    insertRemove(a)
    assert.Eq(0, a.n)
    assert.Eq("ban", a[-7])

    a = { [-7] = "ban" }
    insertRemove(a)
    assert.Nil(a.n)
    assert.Eq(0, #a)
    assert.Eq("ban", a[-7])

    a = { [-1] = "ban" }
    insertRemove(a)
    assert.Eq(0, #a)
    assert.Nil(table.remove(a))
    assert.Eq("ban", a[-1])

    a = { [0] = "ban" }
    assert.Eq(0, #a)
    assert.Eq("ban", table.remove(a))
    assert.Nil(a[0])
  end)

  it("insert at front remove at end", function()
    local a = {}
    table.insert(a, 1, 10)
    table.insert(a, 1, 20)
    table.insert(a, 1, -1)
    assert.Eq(10, table.remove(a))
    assert.Eq(20, table.remove(a))
    assert.Eq(-1, table.remove(a))
    assert.Nil(table.remove(a))

    a = { "c", "d" }
    table.insert(a, 3, "a")
    table.insert(a, "b")
    assert.Eq("c", table.remove(a, 1))
    assert.Eq("d", table.remove(a, 1))
    assert.Eq("a", table.remove(a, 1))
    assert.Eq("b", table.remove(a, 1))
    assert.Nil(table.remove(a, 1))
    assert.Eq(0, #a)
    assert.Nil(a.n)

    a = { 10, 20, 30, 40 }
    assert.Nil(table.remove(a, #a + 1))
    assert.False(pcall(table.remove, a, 0))
    assert.Eq(40, a[#a])
    assert.Eq(40, table.remove(a, #a))
    assert.Eq(30, a[#a])
    assert.Eq(20, table.remove(a, 2))
    assert.Eq(30, a[#a])
    assert.Eq(2, #a)
  end)

  it("table library with metamethods", function()
    local function check(proxy, tbl)
      for i = 1, 10 do
        table.insert(proxy, 1, i)
      end
      assert.Eq(10, #proxy)
      assert.Eq(10, #tbl)
      assert.NotNil(proxy[1])
      for i = 1, 10 do
        assert.Eq(11 - i, tbl[i])
      end
      table.sort(proxy)
      for i = 1, 10 do
        assert.Eq(i, tbl[i])
        assert.Eq(i, proxy[i])
      end
      assert.Eq("1,2,3,4,5,6,7,8,9,10", table.concat(proxy, ","))
      for i = 1, 8 do
        assert.Eq(i, table.remove(proxy, 1))
      end
      assert.Eq(2, #proxy)
      assert.Eq(2, #tbl)
      assert.Eq({ 9, 10 }, { table.unpack(proxy) })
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
    assert.Eq(10, count)

    tbl = setmetatable({}, {
      __index = function(_, k) return k + 1 end,
      __len = function() return 5 end,
    })
    assert.Eq("2;3;4;5;6", table.concat(tbl, ";"))
  end)

  it("insert length wraps around", function()
    local tbl = setmetatable({}, { __len = function() return math.maxinteger end })
    table.insert(tbl, 20)
    local k, v = next(tbl)
    assert.Eq(math.mininteger, k)
    assert.Eq(20, v)
  end)

  it("next after shifting keys", function()
    local a = {}
    for i = 1, 1000 do
      a[i] = i
      a[i - 1] = nil
    end
    assert.Eq(1000, next(a, nil))
    assert.Nil(next(a, 1000))
    assert.Nil(next({}))
    assert.Nil(next({}, nil))
  end)

  it("empty loops", function()
    for _ in pairs({}) do
      fail("not here")
    end
    for _ = 1, 0 do
      fail("not here")
    end
    for _ = 0, 1, -1 do
      fail("not here")
    end
    local a
    for _ = 1, 1 do
      assert.Nil(a)
      a = 1
    end
    assert.NotNil(a)
    a = nil
    for _ = 1, 1, -1 do
      assert.Nil(a)
      a = 1
    end
    assert.NotNil(a)
  end)

  local function count(from, to, step)
    local a = 0
    for _ = from, to, step do
      a = a + 1
    end
    return a
  end

  it("floats in numeric for", function()
    assert.Eq(1, count(1, 1, 1))
    assert.Eq(1, count(10000, 1e4, -1))
    assert.Eq(0, count(1, 0.99999, 1))
    assert.Eq(0, count(9999, 1e4, -1))
    assert.Eq(1, count(1, 0.99999, -1))
    assert.Eq(10, count(0, 0.999999999, 0.1))
    assert.Eq(1, count(1.0, 1, 1))
    assert.Eq(1, count(-1.5, -1.5, 1))
    assert.Eq(1, count(1e6, 1e6, -1))
    assert.Eq(0, count(1.0, 0.99999, 1))
    assert.Eq(0, count(99999, 1e5, -1.0))
    assert.Eq(1, count(1.0, 0.99999, -1))
  end)

  it("for control variable is const", function()
    local st, msg = load("for i = 1, 10 do i = 10 end")
    assert.Nil(st)
    assert.Contains(msg, "assign to const variable 'i'")
    st, msg = load("for v, k in pairs{} do v = 10 end")
    assert.Nil(st)
    assert.Contains(msg, "assign to const variable 'v'")
  end)

  it("for string conversion", function() assert.Eq(5, count("10", "1", "-2")) end)

  it("for loop types", function()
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
    assert.Eq(all("float", 10), types(1.0, 10, 1))
    assert.Eq(all("float", 10), types(-1, -10, -1.0))
    assert.Eq(all("integer", 11), types(m, m - 10, -1))
    assert.Eq(all("integer", 10), types(1, 10.9, 1))
    assert.Eq(all("integer", 10), types(10, 0.001, -1))
    assert.Eq(all("integer", 10), types(1, "10.8", 1))
    assert.Eq(all("integer", 6), types(9, "3.4", -1))
    assert.Eq(all("integer", 4), types(0, " -3.4  ", -1))
    assert.Eq(all("integer", 2), types(100, "96.3", -2))

    local c = 0
    for i = 1, math.huge do
      if i > 10 then break end
      assert.Eq("integer", math.type(i))
      c = c + 1
    end
    assert.Eq(10, c)

    c = 0
    for i = -1, -math.huge, -1 do
      if i < -10 then break end
      assert.Eq("integer", math.type(i))
      c = c + 1
    end
    assert.Eq(10, c)

    assert.Eq(0, count(math.mininteger, -10e100, 1))
    assert.Eq(0, count(math.maxinteger, 10e100, -1))
  end)

  it("numeric for overflow cases", function()
    local function checkfor(from, to, step, expected)
      local seen = {}
      for i = from, to, step do
        seen[#seen + 1] = i
      end
      assert.Eq(expected, seen)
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
      assert.Eq(c, i)
      c = c + step
    end
    c = maxi
    for i = maxi, mini, -step do
      assert.Eq(c, i)
      c = c - step
    end

    checkfor(maxi, maxi, maxi, { maxi })
    checkfor(maxi, maxi, mini, { maxi })
    checkfor(mini, mini, maxi, { mini })
    checkfor(mini, mini, mini, { mini })
  end)

  it("for step zero", function()
    assert.Error(function()
      for _ = 1, 10, 0 do
      end
    end, "'for' step is zero")
    assert.Error(function()
      for _ = 1, -10, 0 do
      end
    end, "'for' step is zero")
    assert.Error(function()
      for _ = 1.0, -10, 0.0 do
      end
    end, "'for' step is zero")
  end)

  it("generic for arguments", function()
    local function f(n, p)
      local tbl = {}
      for i = 1, p do
        tbl[i] = i * 10
      end
      return function(_, n, ...)
        assert.Eq(0, select("#", ...))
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
      assert.Eq({ 10, 20, 30 }, { a, b, c, d })
    end
    assert.Eq(5, x)
  end)

  it("pairs metamethod", function()
    local a = {}
    local x, y, z = pairs(a)
    assert.Eq("function", type(x))
    assert.Eq(a, y)
    assert.Nil(z)

    local function foo(e, i)
      assert.Eq(a, e)
      if i <= 10 then return i + 1, i + 2 end
    end
    setmetatable(a, { __pairs = function(x) return foo, x, 0 end })
    local i = 0
    for k, v in pairs(a) do
      i = i + 1
      assert.Eq(i, k)
      assert.Eq(k + 1, v)
    end
    assert.Eq(11, i)
  end)

  it("ipairs uses index", function()
    local a = setmetatable({ n = 10 }, {
      __index = function(tbl, k)
        if k <= tbl.n then return k * 10 end
      end,
    })
    local i = 0
    for k, v in ipairs(a) do
      i = i + 1
      assert.Eq(i, k)
      assert.Eq(i * 10, v)
    end
    assert.Eq(a.n, i)
  end)

  it("yield inside pairs metamethod", function()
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
    assert.Eq({ 30, 20, 10 }, res)
  end)
end)
