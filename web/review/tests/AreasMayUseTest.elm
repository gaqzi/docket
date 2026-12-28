module AreasMayUseTest exposing (all)

import AreasMayUse exposing (rule)
import Dict
import Review.Project
import Review.Test
import Test exposing (Test, describe, test)


all : Test
all =
    describe "AreasMayUse"
        [ describe "an import the areas do not allow is refused"
            (List.map refusesImport
                [ { name = "threads importing work"
                  , importer = "Threads.Press"
                  , imported = "Work.WorkLines"
                  , message = "threads may not use work"
                  , mayUse = "threads may use: sessions, connection, state, kit."
                  }
                , { name = "work importing threads, though ui, listed before work, holds web/"
                  , importer = "Work.WorkSection"
                  , imported = "Threads.Press"
                  , message = "work may not use threads"
                  , mayUse = "work may use: sessions, connection, state, kit."
                  }
                , { name = "kit, which may use nothing, importing connection"
                  , importer = "Kit.HeldShift"
                  , imported = "Connection.Effect"
                  , message = "kit may not use connection"
                  , mayUse = "kit may use: nothing."
                  }
                , { name = "a module in state's Snapshot folder importing one of Changes"
                  , importer = "State.Snapshot.FileContent"
                  , imported = "State.Changes.Change"
                  , message = "state/Snapshot may not use Changes"
                  , mayUse = "state/Snapshot may use: nothing."
                  }
                , { name = "State.Snapshot itself, which counts as Snapshot, importing one of Changes"
                  , importer = "State.Snapshot"
                  , imported = "State.Changes.Change"
                  , message = "state/Snapshot may not use Changes"
                  , mayUse = "state/Snapshot may use: nothing."
                  }
                , { name = "a module of state's Snapshot importing one of a folder within does not list"
                  , importer = "State.Snapshot.FileContent"
                  , imported = "State.Other.Foo"
                  , message = "state/Snapshot may not use Other"
                  , mayUse = "state/Snapshot may use: nothing."
                  }
                , { name = "a module of a folder within does not list importing one of Changes"
                  , importer = "State.Other.Foo"
                  , imported = "State.Changes.Change"
                  , message = "state/Other may not use Changes"
                  , mayUse = "state/Other may use: nothing."
                  }
                ]
            )
        , describe "an import the areas allow passes"
            (List.map passes
                [ { name = "work importing sessions, another area it may use"
                  , importer = "Work.WorkSection"
                  , imported = "Sessions.Rename"
                  }
                , { name = "threads importing a module of its own"
                  , importer = "Threads.Press"
                  , imported = "Threads.ThreadCard"
                  }
                , { name = "a module of state's Changes importing State.Snapshot"
                  , importer = "State.Changes.Change"
                  , imported = "State.Snapshot"
                  }
                , { name = "a module of state's Snapshot importing another of Snapshot"
                  , importer = "State.Snapshot.FileContent"
                  , imported = "State.Snapshot.Bead"
                  }
                , { name = "a module of a package, which stands in no area, is free to use"
                  , importer = "Kit.HeldShift"
                  , imported = "Dict"
                  }
                , { name = "Main, which stands in no area, may import any of them"
                  , importer = "Main"
                  , imported = "Work.WorkLines"
                  }
                ]
            )
        , describe "a module in no subject's folder is refused, though ui holds web/"
            (List.map refusesPlace
                [ { name = "a module right in web/src", moduleName = "Odd" }
                , { name = "a module in a folder no subject lists", moduleName = "Odd.Thing" }
                , { name = "a module in a folder named Main", moduleName = "Main.Foo" }
                ]
            )
        , describe "without an areas file it can read, a module is refused and its imports are not checked"
            (List.map refusesAreasFile
                [ { name = "no areas file"
                  , files = []
                  , importer = "Threads.Press"
                  , imported = "Work.WorkLines"
                  , details = "There is no such file."
                  }
                , { name = "no areas file refuses Main too"
                  , files = []
                  , importer = "Main"
                  , imported = "Work.WorkLines"
                  , details = "There is no such file."
                  }
                , { name = "an areas file that is not JSON"
                  , files = [ ( areasPath, "{ \"areas\": " ) ]
                  , importer = "Threads.Press"
                  , imported = "Work.WorkLines"
                  , details = "Problem with the given value:\n\n\"{ \\\"areas\\\": \"\n\nThis is not valid JSON! Unexpected end of JSON input"
                  }
                , { name = "a within whose folder has a string for its list is named"
                  , files = [ ( areasPath, String.replace "\"Changes\": [\"Snapshot\"]" "\"Changes\": \"Snapshot\"" areas ) ]
                  , importer = "Threads.Press"
                  , imported = "Work.WorkLines"
                  , details = "Problem with the value at json.areas.state.within.Changes:\n\n    \"Snapshot\"\n\nExpecting a LIST"
                  }
                , { name = "a may_use that is a string is named, not skipped as absent"
                  , files = [ ( areasPath, String.replace "\"may_use\": [\"kit\"]" "\"may_use\": \"kit\"" areas ) ]
                  , importer = "Threads.Press"
                  , imported = "Work.WorkLines"
                  , details = "Problem with the value at json.areas.state['may_use']:\n\n    \"kit\"\n\nExpecting a LIST"
                  }
                , { name = "a dirs that is a string is named"
                  , files = [ ( areasPath, String.replace "[\"web/src/Kit/\"]" "\"web/src/Kit/\"" areas ) ]
                  , importer = "Threads.Press"
                  , imported = "Work.WorkLines"
                  , details = "Problem with the value at json.areas.kit.dirs:\n\n    \"web/src/Kit/\"\n\nExpecting a LIST"
                  }
                ]
            )
        ]


refusesImport : { name : String, importer : String, imported : String, message : String, mayUse : String } -> Test
refusesImport row =
    test row.name <|
        \() ->
            importing row.importer row.imported
                |> review [ ( areasPath, areas ) ]
                |> Review.Test.expectErrorsForModules
                    [ ( row.importer
                      , [ Review.Test.error
                            { message = row.message
                            , details = [ row.mayUse ++ " The areas are in .beads/workflow-project-areas.json." ]
                            , under = row.imported
                            }
                        ]
                      )
                    ]


passes : { name : String, importer : String, imported : String } -> Test
passes row =
    test row.name <|
        \() ->
            importing row.importer row.imported
                |> review [ ( areasPath, areas ) ]
                |> Review.Test.expectNoErrors


refusesPlace : { name : String, moduleName : String } -> Test
refusesPlace row =
    test row.name <|
        \() ->
            ("module " ++ row.moduleName ++ " exposing (a)\n\n\na =\n    1\n")
                |> review [ ( areasPath, areas ) ]
                |> Review.Test.expectErrorsForModules
                    [ ( row.moduleName
                      , [ Review.Test.error
                            { message = row.moduleName ++ " stands in no area"
                            , details = [ "Move it to the folder of the area it is about. The areas are in .beads/workflow-project-areas.json." ]
                            , under = "module " ++ row.moduleName ++ " exposing (a)"
                            }
                        ]
                      )
                    ]


refusesAreasFile : { name : String, files : List ( String, String ), importer : String, imported : String, details : String } -> Test
refusesAreasFile row =
    test row.name <|
        \() ->
            importing row.importer row.imported
                |> review row.files
                |> Review.Test.expectErrorsForModules
                    [ ( row.importer
                      , [ Review.Test.error
                            { message = ".beads/workflow-project-areas.json is missing or cannot be read"
                            , details = [ row.details ]
                            , under = "module " ++ row.importer ++ " exposing (a)"
                            }
                        ]
                      )
                    ]


importing : String -> String -> String
importing importer imported =
    "module " ++ importer ++ " exposing (a)\n\nimport " ++ imported ++ " exposing (x)\n\n\na =\n    x\n"


review : List ( String, String ) -> String -> Review.Test.ReviewResult
review files source =
    Review.Test.runOnModulesWithProjectData
        (Review.Project.addExtraFiles (Dict.fromList files) Review.Project.new)
        rule
        [ source ]


areasPath : String
areasPath =
    "../.beads/workflow-project-areas.json"


areas : String
areas =
    """
{ "areas": {
    "docket": { "dirs": ["script/", "test/"] },
    "kit": { "dirs": ["web/src/Kit/"], "may_use": [] },
    "state": {
        "dirs": ["web/src/State/"],
        "may_use": ["kit"],
        "within": { "Snapshot": [], "Changes": ["Snapshot"] }
    },
    "connection": { "dirs": ["web/src/Connection/"], "may_use": ["state", "kit"] },
    "sessions": { "dirs": ["web/src/Sessions/"], "may_use": ["connection", "state", "kit"] },
    "threads": { "dirs": ["web/src/Threads/"], "may_use": ["sessions", "connection", "state", "kit"] },
    "ui": { "side": true, "dirs": ["web/", "e2e/"] },
    "work": { "dirs": ["web/src/Work/"], "may_use": ["sessions", "connection", "state", "kit"] }
} }
"""
