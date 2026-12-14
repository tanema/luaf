local json = require("encoding.json")

describe("jsonlib", function()
  it("marshal", function()
    local data = { name = { first = "bobby", last = "tables" }, age = 22 }
    local expected = '{"name":{"first":"bobby","last":"tables"},"age":22}'
    assert.Eq(expected, json.marshal(data))

    data.trick = data
    assert.NoError(function() json.marshal(data) end)

    data = { [data] = "test" }
    assert.Error(function() json.marshal(data) end, "cannot marshal a key value that is a table")

    data = { 1, 2, 3, 4, age = 22 }
    assert.Error(function() json.marshal(data) end, "mixed keyed and indexed table")

    data = { 1, 2, 3, 4 }
    expected = "[1,2,3,4]"
    assert.Eq(expected, json.marshal(data))

    assert.Eq("null", json.marshal(nil))
    assert.Eq("22", json.marshal(22))
    assert.Eq('"test"', json.marshal("test"))
    assert.Eq("true", json.marshal(true))
    assert.Eq("false", json.marshal(false))
  end)

  it("unmarshal", function()
    local data = '{"name":{"first":"bobby","last":"tables"},"age":22}'
    local expected = { name = { first = "bobby", last = "tables" }, age = 22 }
    assert.Eq(expected, json.unmarshal(data))

    data = "[1, 2, 3, 4]"
    expected = { 1, 2, 3, 4 }
    assert.Eq(expected, json.unmarshal(data))

    assert.Nil(json.unmarshal("null"))
    assert.Eq(22, json.unmarshal("22"))
    assert.Eq("test", json.unmarshal('"test"'))
    assert.True(json.unmarshal("true"))
    assert.False(json.unmarshal("false"))
  end)
end)
