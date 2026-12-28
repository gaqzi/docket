module Work.IdleLineTest exposing (suite)

import Expect
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Kit.RichText as RichText
import Page.BeadTitles as BeadTitles
import Page.Modals as Modals
import Page.Page as Page
import Page.PageView as PageView
import Sessions.IdleFixtures exposing (eachAbout, headersMarked, idleAbout, idleAt, idleBoard, idleFlagged, idleInTwo, idleRunning, idleStart, idleWith, idleWorkLine, nothingAbout, statusReads, unitEnterEvent, workTabReads)
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.ThreadsFixtures exposing (onWork)


suite : Test
suite =
    describe "IdleLine"
        [ idleOnWork
        ]


{-| Session s1 "Fix fonts" runs in project "shop", with docket on and no threads,
and docket flags it as idle since 10:42 UTC on the day of the page's last reply.
-}
idleOnWork : Test
idleOnWork =
    describe "an idle session on the Work tab"
        [ idleLine
        ]


idleLine : Test
idleLine =
    describe "its line"
        [ test "below the line stand the owner's message and the session's response with its bold, then Remove" <|
            \_ ->
                idleStart
                    |> idleAbout
                    |> Expect.all
                        [ Query.find [ dataPart "last-prompt" ] >> Query.has [ text "You:", text "Make the headings smaller" ]
                        , Query.find [ dataPart "last-response" ] >> Query.has [ text "Session:", text "Done: the headings are " ]
                        , Query.find [ dataPart "last-response" ] >> Query.find [ tag "strong" ] >> Query.has [ text "20 px" ]
                        , Query.find [ dataPart "remove" ] >> Query.has [ tag "button", exactText "Remove" ]
                        ]
        , test "its project's header is marked" <|
            \_ ->
                idleStart
                    |> headersMarked [ "true" ]
        , test "with no message and no response only Remove stands under the line" <|
            \_ ->
                idleWith [ idleRunning ] [ { idleFlagged | lastPrompt = Nothing, lastMessageDoc = [] } ]
                    |> idleAbout
                    |> Expect.all
                        [ Query.hasNot [ dataPart "last-prompt" ]
                        , Query.hasNot [ dataPart "last-response" ]
                        , Query.has [ dataPart "remove" ]
                        ]
        , describe "says since when it is idle in the place of the session file's status, marked"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleWith [ { idleRunning | status = row.status } ] [ { idleFlagged | idleSince = Just row.since } ]
                                |> statusReads row.want True
                )
                [ { name = "since today, for a file that says idle", status = "idle", since = idleAt 10 42, want = "idle since 10:42" }
                , { name = "since today, for a file that says busy", status = "busy", since = idleAt 10 42, want = "idle since 10:42" }
                , { name = "since the day before", status = "idle", since = idleAt -1 59, want = "idle since yesterday 23:59" }
                ]
            )
        , test "a session waiting in its terminal reads waiting with its reason, marked, with no messages and no Remove" <|
            \_ ->
                idleWith [ { idleRunning | status = "waiting", waitingFor = "permission prompt" } ] [ idleFlagged ]
                    |> Expect.all
                        [ statusReads "waiting: permission prompt" True
                        , nothingAbout
                        ]
        , test "when the session becomes busy the mark, the messages and Remove go, with no reload" <|
            \_ ->
                idleStart
                    |> apply [ idleBoard 2 [ { idleRunning | status = "busy" } ] [] [] ]
                    |> Expect.all
                        [ statusReads "busy" False
                        , nothingAbout
                        , headersMarked [ "false" ]
                        , workTabReads "Work"
                        ]
        , test "a flagged session that no process holds keeps a line under its folder's project, with the mark, both messages and Remove" <|
            \_ ->
                idleWith [] [ idleFlagged ]
                    |> Expect.all
                        [ viewing >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                        , idleWorkLine >> Query.find [ dataPart "label" ] >> Query.has [ exactText "Fix fonts" ]
                        , statusReads "idle since 10:42" True
                        , idleAbout >> Query.has [ dataPart "last-prompt" ]
                        , idleAbout >> Query.has [ dataPart "last-response" ]
                        , idleAbout >> Query.has [ dataPart "remove" ]
                        ]
        , test "a press or a hover on a bead, or a press on a file, in the response is for the session and its project" <|
            \_ ->
                let
                    linked : Snapshot.Session
                    linked =
                        { idleFlagged | lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Fixed dk-9 in /w/shop/web/cart.go:12" ] ] }

                    response : Page.Model -> Query.Single Page.Msg
                    response =
                        idleAbout >> Query.find [ dataPart "last-response" ]
                in
                apply [ TestPage.boardLoaded { emptyBoard | running = [ idleRunning ], prefixes = [ "dk" ], sessions = [ linked ] } ] onWork
                    |> Expect.all
                        [ response
                            >> Query.find [ dataPart "bead-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (Page.ModalsMsg (Modals.BeadOpened "dk-9" "/w/shop"))
                        , response
                            >> Query.find [ dataPart "bead-link" ]
                            >> Event.simulate (Event.custom "mouseenter" unitEnterEvent)
                            >> Event.expect (Page.BeadTitlesMsg (BeadTitles.BeadHovered "dk-9" "/w/shop" { left = 10, bottom = 36 }))
                        , response
                            >> Query.find [ dataPart "file-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (Page.ModalsMsg (Modals.FileOpened "s1" "/w/shop/web/cart.go" (Just 12)))
                        ]
        , test "the browser's title does not count an idle session" <|
            \_ ->
                idleStart
                    |> PageView.document
                    |> .title
                    |> Expect.equal "docket"
        , test "a session with lines in two projects shows the mark, the messages and Remove on both and marks both headers" <|
            \_ ->
                idleInTwo
                    |> Expect.all
                        [ eachAbout 2 (Query.has [ dataPart "last-prompt" ])
                        , eachAbout 2 (Query.has [ dataPart "last-response" ])
                        , eachAbout 2 (Query.has [ dataPart "remove" ])
                        , viewing
                            >> Query.findAll [ dataPart "status", attribute (Html.Attributes.attribute "data-marked" "true") ]
                            >> Query.count (Expect.equal 2)
                        , headersMarked [ "true", "true" ]
                        ]
        ]
