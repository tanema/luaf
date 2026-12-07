local t = require("internal.runtime.lib.test")
local tblTests = {}

function tblTests.testTableConcat()
  t.assert.Eq("1:2:3", table.concat({ 1, 2, 3 }, ":"))
  t.assert.Eq("1:2:3", table.concat({ 1, 2, 3 }, ":", 1))
  t.assert.Eq("1:2:3", table.concat({ 1, 2, 3 }, ":", 1, 3))
  t.assert.Eq("2:3", table.concat({ 1, 2, 3 }, ":", 2))
  t.assert.Eq("1:2:3", table.concat({ name = "tim", 1, 2, 3 }, ":"))
  t.assert.Eq("", table.concat({}))
  t.assert.Eq("", table.concat({}, "x"))
  t.assert.Eq("\0.\0.\0\1.\0.\0\1\2", table.concat({ "\0", "\0\1", "\0\1\2" }, ".\0."))
  t.assert.Eq("", table.concat({ "a", "b", "c" }, ",", 1, 0))
  t.assert.Eq("a", table.concat({ "a", "b", "c" }, ",", 1, 1))
  t.assert.Eq("a,b", table.concat({ "a", "b", "c" }, ",", 1, 2))
  t.assert.Eq("b,c", table.concat({ "a", "b", "c" }, ",", 2))
  t.assert.Eq("c", table.concat({ "a", "b", "c" }, ",", 3))
  t.assert.Eq("", table.concat({ "a", "b", "c" }, ",", 4))
end

function tblTests.testTableKeys()
  t.assert.Eq(0, #table.keys({ 1, 2, 3 }))
  t.assert.Eq(1, #table.keys({ 1, 2, 3, name = "tim" }))
end

function tblTests.testTableInsert()
  local a = {}
  table.insert(a, 2)
  t.assert.Eq(2, a[1])
  t.assert.Len(a, 1)
  table.insert(a, 1, 1)
  t.assert.Eq(1, a[1])
  t.assert.Eq(2, a[2])
  t.assert.Len(a, 2)
  table.insert(a, 3, 3)
  t.assert.Eq(1, a[1])
  t.assert.Eq(2, a[2])
  t.assert.Eq(3, a[3])
  t.assert.Len(a, 3)
  t.assert.Error(function() table.insert(a, 40, 1) end, "position out of bounds")
  t.assert.Error(function() table.insert(a, -1, 1) end, "position out of bounds")
  t.assert.Error(function() table.insert(a, "bad arg", 1) end, "number expected, got string")
  t.assert.Error(function() table.insert() end, "table expected")
end

function tblTests.testTableMove()
  t.assert.Error(function() table.move(1, 2, 3, 4) end, "bad argument #1 to 'table.move'")

  local a = { 10, 20, 30, 40 }
  table.move(a, 1, 4, 2, a)
  t.assert.Eq(a, { 10, 10, 20, 30, 40 })

  t.assert.Eq(table.move({ 10, 20, 30 }, 1, 3, 2), { 10, 10, 20, 30 })
  t.assert.Eq(table.move({ 10, 20, 30 }, 1, 3, 3), { 10, 20, 10, 20, 30 })
  t.assert.Eq(table.move({ 10, 20, 30 }, 2, 3, 1), { 20, 30, 30 })
  t.assert.Eq(table.move({ 10, 20, 30 }, 1, 3, 1, {}), { 10, 20, 30 })
  t.assert.Eq(table.move({ 10, 20, 30 }, 1, 0, 3, {}), {})
  t.assert.Eq(table.move({ 10, 20, 30 }, 1, 10, 1), { 10, 20, 30 })
end

function tblTests.testTableRemove()
  local a = { 1, 2, 3, 4 }
  t.assert.Error(function() table.remove(a, 0) end, "position out of bounds")
  t.assert.Error(function() table.remove(a, 10) end, "position out of bounds")
  local b = table.remove(a)
  t.assert.Eq(a, { 1, 2, 3 })
  t.assert.Eq(b, 4)

  b = table.remove(a, 2)
  t.assert.Eq(a, { 1, 3 })
  t.assert.Eq(b, 2)

  table.remove(a)
  table.remove(a)
  t.assert.Eq(a, {})
end

function tblTests.testTableSortDefault()
  local a = {}
  table.sort(a)

  a = { 5, 4, 3, 2, 1 }
  table.sort(a)
  t.assert.Eq({ 1, 2, 3, 4, 5 }, a)

  a = { "e", "d", "c", "b", "a" }
  table.sort(a)
  t.assert.Eq({ "a", "b", "c", "d", "e" }, a)

  a = { 1.5, 1.4, 1.3, 1.2, 1.1 }
  table.sort(a)
  t.assert.Eq({ 1.1, 1.2, 1.3, 1.4, 1.5 }, a)

  local maxint = math.maxinteger
  a = { maxint, maxint - 2, maxint - 1 }
  table.sort(a)
  t.assert.True(a[1] == maxint - 2 and a[2] == maxint - 1 and a[3] == maxint)

  local mt = {
    __lt = function(l, r) return l.v < r.v end,
  }
  a = { setmetatable({ v = 3 }, mt), setmetatable({ v = 1 }, mt), setmetatable({ v = 2 }, mt) }
  table.sort(a)
  t.assert.Eq(1, a[1].v)
  t.assert.Eq(2, a[2].v)
  t.assert.Eq(3, a[3].v)

  t.assert.Error(function() table.sort(a, "nope") end, "bad argument #2 to 'table.sort'")
end

function tblTests.testTableSortFn()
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
  t.assert.Eq({ 1, 2, 3, 4, 5, 6 }, tbl)
end

function tblTests.testTablePack()
  local a = table.pack()
  t.assert.Nil(a[1])
  t.assert.Len(a, 0)

  a = table.pack(table)
  t.assert.Eq(table, a[1])
  t.assert.Len(a, 1)

  a = table.pack(nil, nil, nil, nil)
  t.assert.Nil(a[1])
  t.assert.Len(a, 4)
end

function tblTests.testTableLen()
  local a = { 1, 2, 3 }
  t.assert.Len(a, 3)

  a = {}
  t.assert.Len(a, 0)

  a = { test = "test" }
  t.assert.Len(a, 0)

  a = {}
  local lim = 2000
  for i = 1, lim do
    a[i] = i
  end
  t.assert.Len(a, lim)
end

function tblTests.testTableUnpack()
  local a = {}
  local lim = 2000
  for i = 1, lim do
    a[i] = i
  end

  t.assert.Eq(#a, lim)
  t.assert.Eq(lim, select(lim, table.unpack(a)), "select last")
  t.assert.Eq(lim, select("#", table.unpack(a)), "select count")
  t.assert.True(1 == table.unpack(a))
  t.assert.Eq(lim - 2, ({ table.unpack(a, lim - 2) })[1])
  t.assert.Eq(lim, ({ table.unpack(a, lim - 2) })[3])
  t.assert.Nil(next({ table.unpack(a, 11, 10) })) -- no elements

  local x, y, z = table.unpack(a, 10, 11)
  t.assert.Eq(10, x)
  t.assert.Eq(11, y)
  t.assert.Nil(z)

  x, y = table.unpack(a, 10, 10)
  t.assert.Eq(10, x)
  t.assert.Nil(y)

  local d, e = table.unpack({ 1 })
  t.assert.Eq(1, d)
  t.assert.Nil(e)

  d, e = table.unpack({ 1, 2 }, 1, 1)
  t.assert.Eq(1, d)
  t.assert.Nil(e)
end

function tblTests.testTableUnpackExt()
  local a = {}
  local lim = 2000
  for i = 1, lim do
    a[i] = i
  end

  local b = { table.unpack(a) }
  t.assert.Len(b, lim)
  t.assert.Eq(lim, b[lim])
  t.assert.Eq(1, b[1])
  local c = { table.unpack(a, lim - 2) }
  t.assert.Len(c, 3)
  local d = { table.unpack(a, 10, 6) }
  t.assert.Nil(next(d))
end

return tblTests
