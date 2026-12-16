pluginManagement {
    plugins {
        val kotlinVersion = "2.2.20"
        kotlin("jvm") version kotlinVersion
        id("org.jetbrains.kotlin.plugin.serialization") version kotlinVersion apply false
    }
}
