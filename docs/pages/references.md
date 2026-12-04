---
layout: doc
title: References used for Implementation
tags: luaf
---

This repo is not an island. I learned a lot about implementing this from the following
sources and possibly used parts of them as well:

- Implementations
    - [Lua](https://lua.org/) [source](https://github.com/lua/lua)
    - [Lua 5.4 Reference Manual](https://www.lua.org/manual/5.4/)
    - [New additions to LuaJIT](https://github.com/LuaJIT/LuaJIT/issues/1475)
    - [Incomplete Lua bytecode reference](https://the-ravi-programming-language.readthedocs.io/en/latest/lua_bytecode_reference.html)
- Tools
    - [Huge Lua Toolkit](https://github.com/lunarmodules/Penlight)
    - [Lua bytecode explorer](https://www.luac.nl/)
- Other Lua Implementations and Languages
    - [glua a good reference how someone else did it in Go](https://github.com/yuin/gopher-lua)
    - [Roblox Typesafe lua](https://luau.org/)
    - [Lune Luau Standalone Runtime](https://github.com/lune-org/lune)
    - [LuaJIT](https://github.com/LuaJIT/LuaJIT)
    - [Language built in go using a JIT](https://github.com/confh/Tiny)
- Performance
    - [Go Performance Patterns](https://goperf.dev)
    - [Go Allocation optimization](https://gist.github.com/CAFxX/e96e8a5c3841d152f16d266a1fe7f8bd)
    - [Cheating the reaper in go](https://mcyoung.xyz/2025/04/21/go-arenas/)
- Tutorials
    - [Great write up on how lua works and tutorial](https://wubingzheng.github.io/build-lua-in-rust/en/)
    - [WASM Intro](https://webassembly.github.io/spec/core/intro/introduction.html)
    - [Understanding Every Byte in a WASM Module](https://danielmangum.com/posts/every-byte-wasm-module/)
    - [Implementing a GC](https://mcyoung.xyz/2022/06/07/alkyne-gc/)
    - [Implementing a small JIT](https://nullprogram.com/blog/2015/03/19/)
    - [Building a jit](https://medium.com/codejitsu/building-a-jit-compiler-from-scratch-part-1-why-build-a-jit-compiler-84cf453b1155)
- Code Formatting
    - [The Hardest Program I’ve Ever Written](https://journal.stuffwithstuff.com/2015/09/08/the-hardest-program-ive-ever-written/)
    - [A prettier printer](https://homepages.inf.ed.ac.uk/wadler/papers/prettier/prettier.pdf)
    - [Strictly Pretty](https://lindig.github.io/papers/strictly-pretty-2000.pdf)
    - [How to write a code formatter](https://yorickpeterse.com/articles/how-to-write-a-code-formatter/)
    - [Writing a basic code formatter](https://www.ntietz.com/blog/writing-basic-code-formatter/)
- Documentation Generation
    - [EmmyLua Annotations](https://emmylua.github.io/annotation.html)
    - [Ldoc Annotations](https://github.com/lunarmodules/ldoc)
    - [LuaDoc Annotations](https://luals.github.io/wiki/annotations/)
- LSP
    - [LSP Spec](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#languageServerProtocol)
    - [JSON RPC Spec](https://www.jsonrpc.org/specification)
    - [EmmyLua LSP](https://github.com/emmylua)
