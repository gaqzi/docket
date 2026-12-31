module Trends.DecodingTest exposing (suite)

{-| What the page makes of a reply of GET /api/trends it cannot read: a field
docket may leave out has its default when absent, and fails the reply when it is
there and unreadable.
-}

import Expect
import Json.Decode as Decode
import State.Snapshot.Trends as Trends
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Reading a reply of Trends"
        (test "takes one that leaves out all it may"
            (\_ ->
                Decode.decodeString Trends.decoder (reply "")
                    |> Expect.ok
            )
            :: List.map
                (\( name, fields ) ->
                    test ("refuses an unreadable " ++ name) <|
                        \_ ->
                            Decode.decodeString Trends.decoder (reply fields)
                                |> Expect.err
                )
                unreadable
        )


{-| The reply with no more than docket always sends, and these fields, which
stand in place of those of the same name.
-}
reply : String -> String
reply fields =
    """{"projects":[],"days":[],"metrics":[],"stories":[]""" ++ fields ++ "}"


unreadable : List ( String, String )
unreadable =
    [ ( "project", ""","project":1""" )
    , ( "day", ""","day":1""" )
    , ( "partial", ""","day":"2026-03-02","partial":1""" )
    , ( "day before", ""","day":"2026-03-02","before":1""" )
    , ( "day after", ""","day":"2026-03-02","after":1""" )
    , ( "middle half", spread """"middle":1""" )
    , ( "tenths", spread """"most":1""" )
    , ( "verdict", ""","verdict":1""" )
    , ( "size of the last group", verdict """"last":"x","lines":[]""" )
    , ( "comparison", metricLine """"compared":1""" )
    , ( "change", comparison """"change":"x\"""" )
    , ( "mark", comparison """"mark":1""" )
    , ( "kinds", comparison """"kinds":1""" )
    , ( "worse of a kind", comparison """"kinds":[{"name":"output","typical":1,"was":1,"worse":1}]""" )
    , ( "discussion", ""","discuss":1""" )
    , ( "latest", ""","discuss":{"latest":1,"stories":[]}""" )
    , ( "agents' tokens of a story", discussed """"agentsTokens":"x\"""" )
    , ( "roles of a story", discussed """"roles":1""" )
    , ( "name to start under", ""","startAs":1""" )
    , ( "workspace", ""","workspace":1""" )
    , ( "stories that stand out", ""","standOut":1""" )
    , ( "roles of one that stands out", standing """"numbers":[],"roles":1""" )
    , ( "over of a number", standing """"numbers":[{"name":"a","unit":"minutes","value":1,"usual":1,"over":1}]""" )
    , ( "what may be behind it", ""","behind":1""" )
    , ( "epic", behind """"epic":1""" )
    , ( "roles that rose", behind """"rose":1""" )
    , ( "epics built as one", ""","builtAsOne":1""" )
    , ( "other projects", ""","othersWorse":1""" )
    ]


spread : String -> String
spread field =
    ""","metrics":[{"name":"a","unit":"minutes","days":[{"typical":1,""" ++ field ++ "}]}]"


verdict : String -> String
verdict fields =
    ""","verdict":{"heading":"h","stories":1,"needed":30,"full":120,""" ++ fields ++ "}"


metricLine : String -> String
metricLine field =
    verdict (""""lines":[{"name":"a","unit":"tokens","have":1,""" ++ field ++ "}]")


comparison : String -> String
comparison field =
    metricLine (""""compared":{"typical":1,"was":1,""" ++ field ++ "}")


discussed : String -> String
discussed field =
    ""","discuss":{"stories":[{"id":"a","title":"A","workingMinutes":1,""" ++ field ++ "}]}"


standing : String -> String
standing fields =
    ""","standOut":[{"id":"a","title":"A","by":"a","times":3,""" ++ fields ++ "}]"


behind : String -> String
behind field =
    ""","behind":{"last":{"features":0,"bugs":0,"tasks":0},"before":{"features":0,"bugs":0,"tasks":0},""" ++ field ++ "}"
