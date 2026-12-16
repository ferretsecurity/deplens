#!/usr/bin/env kotlin
@file:Suppress("UNUSED_VARIABLE")
@file:DependsOn("org.example:library:1.2.3")
@file : DependsOn(
    "org.example:tools:v2", options = ["transitive=false"]
)
