module Page.Guide.WorkTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState, openAttribute)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "tree"
    , "name not sent yet"
    , "name too long"
    , "stalled"
    , "last messages, folded"
    , "last messages, open"
    , "close not sent yet"
    , "close refused"
    , "removed line"
    , "remove asked in Work"
    , "dismiss refused"
    , "no agents"
    , "scheduler runs"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the Work section shows a project holding a session holding unit lines" <|
            \_ ->
                shown
                    |> byCaption "tree"
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.atLeast 8)
                        ]
        , test "a Work sample session has both a unit and the last messages under it" <|
            \_ ->
                shown
                    |> Query.findAll
                        [ dataPiece "work-session"
                        , containing [ dataPiece "unit" ]
                        , containing [ dataPart "last-prompt", containing [ text "You:" ] ]
                        , containing [ dataPart "last-response", containing [ text "Session:" ] ]
                        ]
                    |> Query.count (Expect.atLeast 1)
        , test "the Work section shows a unit with progress" <|
            \_ ->
                shown
                    |> byCaption "tree"
                    |> Query.findAll [ dataPiece "unit", containing [ dataPart "progress" ] ]
                    |> Query.count (Expect.atLeast 1)
        , test "the Work section shows the Message button and an open message box" <|
            \_ ->
                shown
                    |> byCaption "tree"
                    |> Expect.all
                        [ Query.findAll [ dataPart "message-button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "message-box" ] >> Query.count (Expect.atLeast 1)
                        ]
        , test "the guide shows the Rename button, an open rename box and a refused rename" <|
            \_ ->
                shown
                    |> byCaption "tree"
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
                                |> byCaption "tree"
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
                    |> byCaption "tree"
                    |> Expect.all
                        (List.map
                            (\name -> Query.findAll [ dataPiece "unit", dataState name ] >> Query.count (Expect.atLeast 1))
                            [ "working", "blocked", "blocked on you", "blocked until", "stopped", "ready to land", "landed", "other" ]
                        )
        , test "the Work section's icons are the icon table's glyphs, each named by its standing label" <|
            \_ ->
                shown
                    |> byCaption "tree"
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
                    |> byCaption "tree"
                    |> Expect.all
                        [ Query.findAll [ dataPiece "unit", containing [ attribute (Html.Attributes.attribute "aria-expanded" "true") ] ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the Work section shows an unfolded, a folded and a marked project" <|
            \_ ->
                shown
                    |> byCaption "tree"
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project", dataState "unfolded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", dataState "folded" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", containing [ dataPart "header", attribute (Html.Attributes.attribute "data-blocked" "true") ] ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPiece "work-project", dataState "folded" ] >> Query.index 0 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the Work sample lists no session last in its project, as the page does" <|
            \_ ->
                shown
                    |> byCaption "tree"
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
        , describe "a Work sample beside the tree is one session's line of its own"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Expect.all
                                    [ Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 1)
                                    , Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ "name not sent yet"
                , "name too long"
                , "stalled"
                , "last messages, folded"
                , "last messages, open"
                , "close not sent yet"
                , "close refused"
                , "removed line"
                , "remove asked in Work"
                , "dismiss refused"
                ]
            )
        , test "the name not sent yet sample reads Not sent yet beside the name" <|
            \_ ->
                shown
                    |> byCaption "name not sent yet"
                    |> Query.find [ class "session-line" ]
                    |> Query.find [ dataPart "unsent" ]
                    |> Query.has [ exactText "Not sent yet" ]
        , test "the name too long sample is the open rename box with 101 characters, saying at most 100" <|
            \_ ->
                shown
                    |> byCaption "name too long"
                    |> Query.find [ dataPart "rename-box" ]
                    |> Expect.all
                        [ Query.find [ tag "input" ] >> Query.has [ attribute (Html.Attributes.value (String.repeat 101 "x")) ]
                        , Query.has [ dataPart "save" ]
                        , Query.has [ dataPart "cancel" ]
                        , Query.find [ dataPart "rename-limit" ] >> Query.has [ exactText "at most 100 characters" ]
                        ]
        , test "the stalled sample flags its line as stalled, marked as a status" <|
            \_ ->
                shown
                    |> byCaption "stalled"
                    |> Query.findAll [ dataPart "status", attribute (Html.Attributes.attribute "data-marked" "true") ]
                    |> Query.keep (exactText "stalled: idle since 10:42 after a nudge")
                    |> Query.count (Expect.equal 1)
        , describe "a last messages sample holds the owner's message and the session's, each of two lines, under a status marked as idle"
            (List.map
                (\( caption, openFolds ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Expect.all
                                    [ Query.find [ dataPart "status", attribute (Html.Attributes.attribute "data-marked" "true") ]
                                        >> Query.has [ exactText "idle since 10:42" ]
                                    , Query.find [ dataPart "last-prompt" ]
                                        >> Expect.all
                                            [ Query.find [ dataPart "first-line" ] >> Query.has [ text "Make the headings smaller" ]
                                            , Query.find [ dataPart "rest" ] >> Query.has [ text "And the footer links too." ]
                                            , Query.findAll [ tag "details" ] >> Query.count (Expect.equal 1)
                                            , Query.findAll [ tag "details", openAttribute ] >> Query.count (Expect.equal openFolds)
                                            ]
                                    , Query.find [ dataPart "last-response" ]
                                        >> Expect.all
                                            [ Query.find [ dataPart "first-line" ] >> Query.has [ text "The headings are 20 px now." ]
                                            , Query.find [ dataPart "rest" ] >> Query.has [ text "The footer links are next." ]
                                            , Query.findAll [ tag "details" ] >> Query.count (Expect.equal 1)
                                            , Query.findAll [ tag "details", openAttribute ] >> Query.count (Expect.equal openFolds)
                                            ]
                                    ]
                )
                [ ( "last messages, folded", 0 )
                , ( "last messages, open", 1 )
                ]
            )
        , test "the close not sent yet sample reads Not sent yet under its line, with no Close tab" <|
            \_ ->
                shown
                    |> byCaption "close not sent yet"
                    |> Query.find [ dataPart "about" ]
                    |> Expect.all
                        [ Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        , Query.hasNot [ dataPart "close" ]
                        , Query.hasNot [ dataPart "refused" ]
                        ]
        , test "the close refused sample has Close tab and why it was not applied" <|
            \_ ->
                shown
                    |> byCaption "close refused"
                    |> Query.find [ dataPart "about" ]
                    |> Expect.all
                        [ Query.find [ dataPart "close" ] >> Query.has [ tag "button", exactText "Close tab" ]
                        , Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not applied: docket is stopping" ]
                        , Query.hasNot [ dataPart "unsent" ]
                        ]
        , test "the removed line sample reads Removed Fix fonts under the Fix fonts line" <|
            \_ ->
                shown
                    |> byCaption "removed line"
                    |> Expect.all
                        [ Query.find [ dataPart "label" ] >> Query.has [ exactText "Fix fonts" ]
                        , Query.find [ dataPart "about" ]
                            >> Query.find [ dataPart "removed" ]
                            >> Query.children []
                            >> linesRead [ "Removed Fix fonts" ]
                        , Query.hasNot [ dataPart "message-button" ]
                        , Query.hasNot [ dataPart "rename-button" ]
                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "idle" ]
                        ]
        , test "the remove asked in Work sample asks whether to remove Fix fonts, with Yes and No" <|
            \_ ->
                shown
                    |> byCaption "remove asked in Work"
                    |> Query.find [ dataPart "about" ]
                    |> Query.find [ dataPart "remove-question" ]
                    |> Expect.all
                        [ Query.has [ exactText "Remove Fix fonts from the docket?" ]
                        , Query.findAll [ tag "button" ] >> linesRead [ "Yes", "No" ]
                        ]
        , test "the dismiss refused sample is a message not picked up, with why its dismissal was not sent, and Dismiss" <|
            \_ ->
                shown
                    |> byCaption "dismiss refused"
                    |> Expect.all
                        [ Query.find [ dataPart "message" ]
                            >> Expect.all
                                [ Query.find [ dataPart "message-state" ] >> Query.has [ exactText "not picked up, the session has ended" ]
                                , Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not sent: docket is stopping" ]
                                , Query.find [ dataPart "dismiss" ] >> Query.has [ exactText "Dismiss" ]
                                ]
                        , Query.hasNot [ dataPart "message-button" ]
                        , Query.hasNot [ dataPart "rename-button" ]
                        , Query.hasNot [ dataPart "status" ]
                        ]
        , test "the no agents sample says no agents are at work" <|
            \_ ->
                shown
                    |> byCaption "no agents"
                    |> Expect.all
                        [ Query.find [ dataPiece "no-agents" ] >> Query.has [ exactText "No agents at work" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the scheduler runs sample has a run in each standing, and two that are stalled" <|
            \_ ->
                shown
                    |> byCaption "scheduler runs"
                    |> Expect.all
                        [ Query.findAll [ dataPart "run" ] >> Query.count (Expect.equal 10)
                        , Query.findAll [ dataPart "flag" ] >> Query.count (Expect.equal 2)
                        , Query.has [ text ": writing stories, started" ]
                        , Query.has [ text ": stories written, started" ]
                        ]
        ]
