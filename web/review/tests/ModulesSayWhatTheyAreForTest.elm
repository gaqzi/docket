module ModulesSayWhatTheyAreForTest exposing (all)

import ModulesSayWhatTheyAreFor exposing (rule)
import Review.Test
import Test exposing (Test, describe, test)


all : Test
all =
    describe "ModulesSayWhatTheyAreFor"
        (List.map check
            [ { name = "a module with a first comment passes"
              , comment = "{-| Draws the page's buttons.\n-}\n"
              , refused = []
              }
            , { name = "a module with no first comment is refused, by its whole name"
              , comment = ""
              , refused = [ refusal ]
              }
            , { name = "a module with an empty first comment is refused"
              , comment = "{-| -}\n"
              , refused = [ refusal ]
              }
            ]
        )


check : { name : String, comment : String, refused : List Review.Test.ExpectedError } -> Test
check row =
    test row.name <|
        \() ->
            ("module Kit.Button exposing (a)\n\n" ++ row.comment ++ "\n\na =\n    1\n")
                |> Review.Test.run rule
                |> Review.Test.expectErrors row.refused


refusal : Review.Test.ExpectedError
refusal =
    Review.Test.error
        { message = "Kit.Button does not say what it is for"
        , details = [ "Open the module with a comment, {-| ... -}, before the imports. Say what it is for in one sentence." ]
        , under = "Kit.Button"
        }
