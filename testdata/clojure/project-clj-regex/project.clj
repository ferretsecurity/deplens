(defproject example/app "0.1.0"
  :jar-exclusions [#"^lib/.*\.class$"]
  :dependencies [#_[old/example "9.0"] [example/core "1.2.3"]]
  :uberjar-merge-with {#"\.properties$" [slurp str spit]}
  :plugins [[example/build "2.0"]])
