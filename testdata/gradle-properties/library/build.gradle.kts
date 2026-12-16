val codecVersion: String by project

dependencies {
    api("org.example:codec:${codecVersion}")
    testImplementation("org.example:tests:$codecVersion")
}
