dependencies {
    implementation("org.example:codec:${properties["codec.version"]}")
}

kotlin {
    sourceSets {
        commonMain {
            dependencies {
                implementation("org.example:shared:${properties["codec.version"]}")
            }
        }
    }
}
