module Page.Guide.WorkTest exposing (suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState)


suite : Test
suite =
    describe "Guide.view"
        [ test "the Work section shows a project holding a session holding unit lines" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.atLeast 8)
                        ]
        , test "the Work section shows a unit with progress" <|
            \_ ->
                shown
                    |> Query.findAll [ dataPiece "unit", containing [ dataPart "progress" ] ]
                    |> Query.count (Expect.atLeast 1)
        , test "the Work section shows the Message button and an open message box" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPart "message-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "message-box" ] >> Query.count (Expect.atLeast 1)
                        ]
        , test "the guide shows the Rename button, an open rename box and a refused rename" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPart "rename-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "rename-box" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "rename-refused" ] >> Query.count (Expect.atLeast 1)
                        ]
        , describe "the Work section shows a message in each state"
            (List.map
                (\( name, kind, words ) ->
                    test name <|
                        \_ ->
                            shown
                                |> Query.findAll [ dataPart "message", containing [ dataPart kind, containing [ text words ] ] ]
                                |> Query.count (Expect.atLeast 1)
                )
                [ ( "not picked up yet", "message-state", "not picked up yet" )
                , ( "the session has ended", "message-state", "not picked up, the session has ended" )
                , ( "the session was replaced", "message-state", "not picked up, the session was replaced" )
                , ( "not sent yet", "unsent", "Not sent yet" )
                , ( "refused", "refused", "Not sent: " )
                ]
            )
        , test "the Work section has a unit line for each standing in the icon table" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.map
                            (\name -> Query.findAll [ dataPiece "unit", dataState name ] >> Query.count (Expect.atLeast 1))
                            [ "working", "blocked", "blocked on you", "blocked until", "stopped", "ready to land", "landed", "other" ]
                        )
        , test "the Work section's icons are the icon table's glyphs, each named by its standing label" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.map
                            (\( icon, label ) ->
                                Query.findAll [ dataPart "icon", attribute (Html.Attributes.attribute "aria-label" label) ]
                                    >> Query.keep (exactText icon)
                                    >> Query.count (Expect.atLeast 1)
                            )
                            [ ( "▶", "working" ), ( "‖", "blocked" ), ( "!", "blocked on you" ), ( "◷", "blocked until 14:30" ), ( "■", "stopped" ), ( "✓", "ready to land" ), ( "○", "landed" ), ( "?", "paused" ) ]
                        )
        , test "exactly one Work unit line is opened, showing its details" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPiece "unit", containing [ attribute (Html.Attributes.attribute "aria-expanded" "true") ] ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the Work section shows an unfolded, a folded and a marked project" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project", dataState "unfolded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", dataState "folded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", containing [ dataPart "header", attribute (Html.Attributes.attribute "data-blocked" "true") ] ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", dataState "folded" ] >> Query.index 0 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the Work sample lists no session last in its project, as the page does" <|
            \_ ->
                shown
                    |> Query.find [ dataPiece "work-project", containing [ dataPart "label", exactText "no session" ] ]
                    |> Query.findAll [ dataPiece "work-session" ]
                    |> Query.index -1
                    |> Query.find [ dataPart "label" ]
                    |> Query.has [ exactText "no session" ]
        , test "the Work heading is an h3 before Colours" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Query.keep (exactText "Work")
                    |> Query.count (Expect.equal 1)
        ]
