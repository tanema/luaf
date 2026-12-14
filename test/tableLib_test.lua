describe("table lib", function()
  it("table concat", function()
    assert.Eq("1:2:3", table.concat({ 1, 2, 3 }, ":"))
    assert.Eq("1:2:3", table.concat({ 1, 2, 3 }, ":", 1))
    assert.Eq("1:2:3", table.concat({ 1, 2, 3 }, ":", 1, 3))
    assert.Eq("2:3", table.concat({ 1, 2, 3 }, ":", 2))
    assert.Eq("1:2:3", table.concat({ name = "tim", 1, 2, 3 }, ":"))
    assert.Eq("", table.concat({}))
    assert.Eq("", table.concat({}, "x"))
    assert.Eq("\0.\0.\0\1.\0.\0\1\2", table.concat({ "\0", "\0\1", "\0\1\2" }, ".\0."))
    assert.Eq("", table.concat({ "a", "b", "c" }, ",", 1, 0))
    assert.Eq("a", table.concat({ "a", "b", "c" }, ",", 1, 1))
    assert.Eq("a,b", table.concat({ "a", "b", "c" }, ",", 1, 2))
    assert.Eq("b,c", table.concat({ "a", "b", "c" }, ",", 2))
    assert.Eq("c", table.concat({ "a", "b", "c" }, ",", 3))
    assert.Eq("", table.concat({ "a", "b", "c" }, ",", 4))
  end)

  it("table keys", function()
    assert.Eq(0, #table.keys({ 1, 2, 3 }))
    assert.Eq(1, #table.keys({ 1, 2, 3, name = "tim" }))
  end)

  it("table insert", function()
    local a = {}
    table.insert(a, 2)
    assert.Eq(2, a[1])
    assert.Len(a, 1)
    table.insert(a, 1, 1)
    assert.Eq(1, a[1])
    assert.Eq(2, a[2])
    assert.Len(a, 2)
    table.insert(a, 3, 3)
    assert.Eq(1, a[1])
    assert.Eq(2, a[2])
    assert.Eq(3, a[3])
    assert.Len(a, 3)
    assert.Error(function() table.insert(a, 40, 1) end, "position out of bounds")
    assert.Error(function() table.insert(a, -1, 1) end, "position out of bounds")
    assert.Error(function() table.insert(a, "bad arg", 1) end, "number expected, got string")
    assert.Error(function() table.insert() end, "table expected")
  end)

  it("table move", function()
    assert.Error(function() table.move(1, 2, 3, 4) end, "bad argument #1 to 'table.move'")

    local a = { 10, 20, 30, 40 }
    table.move(a, 1, 4, 2, a)
    assert.Eq(a, { 10, 10, 20, 30, 40 })

    assert.Eq(table.move({ 10, 20, 30 }, 1, 3, 2), { 10, 10, 20, 30 })
    assert.Eq(table.move({ 10, 20, 30 }, 1, 3, 3), { 10, 20, 10, 20, 30 })
    assert.Eq(table.move({ 10, 20, 30 }, 2, 3, 1), { 20, 30, 30 })
    assert.Eq(table.move({ 10, 20, 30 }, 1, 3, 1, {}), { 10, 20, 30 })
    assert.Eq(table.move({ 10, 20, 30 }, 1, 0, 3, {}), {})
    assert.Eq(table.move({ 10, 20, 30 }, 1, 10, 1), { 10, 20, 30 })
  end)

  it("table remove", function()
    local a = { 1, 2, 3, 4 }
    assert.Error(function() table.remove(a, 0) end, "position out of bounds")
    assert.Error(function() table.remove(a, 10) end, "position out of bounds")
    local b = table.remove(a)
    assert.Eq(a, { 1, 2, 3 })
    assert.Eq(b, 4)

    b = table.remove(a, 2)
    assert.Eq(a, { 1, 3 })
    assert.Eq(b, 2)

    table.remove(a)
    table.remove(a)
    assert.Eq(a, {})
  end)

  it("table sort default", function()
    local a = {}
    table.sort(a)

    a = { 5, 4, 3, 2, 1 }
    table.sort(a)
    assert.Eq({ 1, 2, 3, 4, 5 }, a)

    a = { "e", "d", "c", "b", "a" }
    table.sort(a)
    assert.Eq({ "a", "b", "c", "d", "e" }, a)

    a = { 1.5, 1.4, 1.3, 1.2, 1.1 }
    table.sort(a)
    assert.Eq({ 1.1, 1.2, 1.3, 1.4, 1.5 }, a)

    local maxint = math.maxinteger
    a = { maxint, maxint - 2, maxint - 1 }
    table.sort(a)
    assert.True(a[1] == maxint - 2 and a[2] == maxint - 1 and a[3] == maxint)

    local mt = {
      __lt = function(l, r) return l.v < r.v end,
    }
    a = { setmetatable({ v = 3 }, mt), setmetatable({ v = 1 }, mt), setmetatable({ v = 2 }, mt) }
    table.sort(a)
    assert.Eq(1, a[1].v)
    assert.Eq(2, a[2].v)
    assert.Eq(3, a[3].v)

    assert.Error(function() table.sort(a, "nope") end, "bad argument #2 to 'table.sort'")
  end)

  it("table sort fn", function()
    local tbl = { 6, 5, 4, 3, 2, 1 }
    table.sort(tbl, function(a, b)
      local aeven = a % 2 == 0
      local beven = b % 2 == 0
      if aeven and beven then
        return 0
      elseif aeven and not beven then
        return -1
      elseif not aeven and beven then
        return 1
      end
      return 0
    end)
    assert.Eq({ 1, 2, 3, 4, 5, 6 }, tbl)
  end)

  it("table pack", function()
    local a = table.pack()
    assert.Nil(a[1])
    assert.Len(a, 0)

    a = table.pack(table)
    assert.Eq(table, a[1])
    assert.Len(a, 1)

    a = table.pack(nil, nil, nil, nil)
    assert.Nil(a[1])
    assert.Len(a, 4)
  end)

  it("table len", function()
    local a = { 1, 2, 3 }
    assert.Len(a, 3)

    a = {}
    assert.Len(a, 0)

    a = { test = "test" }
    assert.Len(a, 0)

    a = {}
    local lim = 2000
    for i = 1, lim do
      a[i] = i
    end
    assert.Len(a, lim)
  end)

  it("table unpack", function()
    local a = {}
    local lim = 2000
    for i = 1, lim do
      a[i] = i
    end

    assert.Eq(#a, lim)
    assert.Eq(lim, select(lim, table.unpack(a)), "select last")
    assert.Eq(lim, select("#", table.unpack(a)), "select count")
    assert.True(1 == table.unpack(a))
    assert.Eq(lim - 2, ({ table.unpack(a, lim - 2) })[1])
    assert.Eq(lim, ({ table.unpack(a, lim - 2) })[3])
    assert.Nil(next({ table.unpack(a, 11, 10) })) -- no elements

    local x, y, z = table.unpack(a, 10, 11)
    assert.Eq(10, x)
    assert.Eq(11, y)
    assert.Nil(z)

    x, y = table.unpack(a, 10, 10)
    assert.Eq(10, x)
    assert.Nil(y)

    local d, e = table.unpack({ 1 })
    assert.Eq(1, d)
    assert.Nil(e)

    d, e = table.unpack({ 1, 2 }, 1, 1)
    assert.Eq(1, d)
    assert.Nil(e)
  end)

  it("table unpack ext", function()
    local a = {}
    local lim = 2000
    for i = 1, lim do
      a[i] = i
    end

    local b = { table.unpack(a) }
    assert.Len(b, lim)
    assert.Eq(lim, b[lim])
    assert.Eq(1, b[1])
    local c = { table.unpack(a, lim - 2) }
    assert.Len(c, 3)
    local d = { table.unpack(a, 10, 6) }
    assert.Nil(next(d))
  end)

  local function countPairs(tbl)
    local n = 0
    for _ in pairs(tbl) do
      n = n + 1
    end
    return n
  end

  it("sparse integer keys", function()
    local tbl = {}
    tbl[1e9] = "far"
    tbl[3] = "c"
    assert.Eq(0, #tbl)
    assert.Eq("far", tbl[1e9])
    assert.Eq("c", tbl[3])
    assert.Eq(2, countPairs(tbl))
  end)

  it("hashed keys move into array", function()
    local tbl = {}
    for i = 5, 2, -1 do
      tbl[i] = i
    end
    assert.Eq(0, #tbl)
    tbl[1] = 1
    assert.Eq(5, #tbl)
    assert.Eq({ 1, 2, 3, 4, 5 }, tbl)
    assert.Eq(5, countPairs(tbl))
  end)

  it("insert moves following hashed key", function()
    local tbl = {}
    tbl[2] = "two"
    table.insert(tbl, "one")
    assert.Eq({ "one", "two" }, tbl)
    assert.Eq(2, countPairs(tbl))

    local mid = { 1, 3 }
    mid[4] = 4
    table.insert(mid, 2, 2)
    assert.Eq({ 1, 2, 3, 4 }, mid)
    assert.Eq(4, #mid)
  end)

  it("move into hashed range", function()
    local dst = {}
    dst[2] = "old"
    dst[4] = "after"
    table.move({ "a", "b", "c" }, 1, 3, 1, dst)
    assert.Eq({ "a", "b", "c", "after" }, dst)
    assert.Eq(4, countPairs(dst))
  end)

  it("pairs visits library tables", function()
    assert.Greater(countPairs(math), 20)
    local seen = {}
    for k in pairs(string) do
      seen[k] = true
    end
    assert.True(seen.format)
  end)

  it("clearing during traversal", function()
    local tbl = { 1, 2, 3, a = 1, b = 2, c = 3, d = 4 }
    for k in pairs(tbl) do
      tbl[k] = nil
    end
    assert.Nil(next(tbl))
  end)

  it("next is raw", function()
    local tbl = setmetatable({ x = 1 }, { __index = function() return "meta" end })
    assert.Eq({ "x", 1 }, { next(tbl) })
    assert.Nil(next(tbl, "x"))
  end)

  it("next invalid key", function()
    assert.Error(function() next({ a = 1 }, "missing") end, "invalid key to 'next'")
  end)

  it("next order and reuse of deleted keys", function()
    local tbl = { 10, 20 }
    tbl.a, tbl.b, tbl.c = 1, 2, 3
    tbl.b = nil
    tbl.b = 4
    local keys = {}
    for k in pairs(tbl) do
      keys[#keys + 1] = k
    end
    assert.Eq({ 1, 2, "a", "b", "c" }, keys)
  end)

  it("many deletes and inserts", function()
    local tbl = {}
    for round = 1, 50 do
      for i = 1, 100 do
        tbl["k" .. round .. "_" .. i] = round
      end
      for i = 1, 100 do
        tbl["k" .. round .. "_" .. i] = nil
      end
    end
    tbl.last = true
    assert.Eq(1, countPairs(tbl))
    assert.Eq({ "last", true }, { next(tbl) })
  end)

  it("pairs is linear", function()
    local tbl = {}
    for i = 1, 100000 do
      tbl["k" .. i] = i
    end
    assert.Eq(100000, countPairs(tbl))
  end)

  it("append is linear", function()
    local tbl = {}
    for i = 1, 200000 do
      tbl[#tbl + 1] = i
    end
    assert.Eq(200000, #tbl)
  end)
end)
