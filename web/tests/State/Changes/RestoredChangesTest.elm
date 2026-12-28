module State.Changes.RestoredChangesTest exposing (suite)

{-| What the owner's first act on a page opened from a report does with the
changes the report saved and docket has not taken: which presses drop them, and
which leave them waiting.
-}

import Connection.Requests as Requests
import Expect exposing (Expectation)
import Feed.FeedSection as FeedSection
import Fixtures
import Main
import Page.Page as Page
import Page.SyncLine as SyncLine
import Page.TopBar as TopBar
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import State.Changes.Change as Change
import State.Changes.SyncFixtures as SyncFixtures exposing (answer, answered, loadedWith, open, ready, savedModel, send, sendRequest, sendShows, twoAnswered, unsentText, withClosable)
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import Threads.Threads as Threads
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "the changes a report saved, on the page opened from it"
        [ typedOverASavedSend
        , pressesThatAlwaysDrop
        , pressesWithNothingToSend
        , sendOfASavedSend
        , pressesThatDropWithSomethingToSend
        ]


typedOverASavedSend : Test
typedOverASavedSend =
    describe "the box of a card in a saved Send"
        [ describe "a typed answer replaces the Send the report saved"
            (List.map
                (\( name, press ) ->
                    test name <|
                        \_ ->
                            pressed press "keep it" <|
                                \msg before ->
                                    Expect.all
                                        [ \m -> Main.requestsFor m msg |> Expect.equal [ answer 1 "c1" "keep it" ]
                                        , apply [ msg ]
                                            >> Expect.all
                                                [ unsentText "c1" (Just "Not sent yet")
                                                , unsentText "c2" Nothing
                                                , sendShows (ready "Send 2 answers")
                                                , waiting 1
                                                ]
                                        ]
                                        before
                )
                [ ( "when the owner presses Use", pressUse )
                , ( "when the owner presses Enter in the box", pressEnter )
                ]
            )
        , describe "a blank box leaves the Send the report saved"
            (List.map
                (\( name, press ) ->
                    test name <|
                        \_ ->
                            pressed press "  " <|
                                \msg before ->
                                    Expect.all
                                        [ \m -> Main.requestsFor m msg |> Expect.equal []
                                        , apply [ msg ] >> waiting 1
                                        ]
                                        before
                )
                [ ( "when the owner presses Use on the blank box", pressUse )
                , ( "when the owner presses Enter in the blank box", pressEnter )
                ]
            )
        ]


pressesThatAlwaysDrop : Test
pressesThatAlwaysDrop =
    describe "a press that drops the saved pick"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        savedPickOn row.page
                            |> Expect.all
                                [ unsentText "c3" (Just "Not sent yet")
                                , \m -> Main.requestsFor m row.msg |> Expect.equal row.asked
                                , apply [ row.msg ]
                                    >> Expect.all
                                        [ waiting row.left
                                        , unsentText "c3" Nothing
                                        ]
                                ]
            )
            [ { name = "picking an option drops the saved pick", page = twoAnswered, msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), left = 1, asked = [ answer 1 "c1" "9090" ] }
            , { name = "an option's key drops the saved pick", page = twoAnswered, msg = Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090"), left = 1, asked = [ answer 1 "c1" "9090" ] }
            , { name = "pressing Later drops the saved pick", page = twoAnswered, msg = Page.ThreadsMsg (Threads.LaterPressed "c1"), left = 1, asked = [ Requests.laterRequest "page-1" "page-1:1" "c1" ] }
            , { name = "the park key drops the saved pick", page = twoAnswered, msg = Page.ThreadsMsg (Threads.ParkKeyed "c1"), left = 1, asked = [ Requests.laterRequest "page-1" "page-1:1" "c1" ] }
            , { name = "the undo key drops the saved pick and takes back the board's card", page = loadedWith (Just "c1") [ answered "c1" "8080", open "c3" ], msg = Page.ThreadsMsg Threads.UndoKeyed, left = 1, asked = [ Requests.undoRequest "page-1" "page-1:1" "c1" ] }
            , { name = "switching the scheduler drops the saved pick", page = twoAnswered, msg = Page.SchedulerPressed True, left = 1, asked = [ changeAsked (Change.SwitchScheduler { on = True }) ] }
            , { name = "turning notifications on drops the saved pick", page = twoAnswered, msg = Page.TopBarMsg (TopBar.PushTurnedOn device), left = 1, asked = [ changeAsked (Change.Notify { on = True, device = device }) ] }
            , { name = "turning notifications off drops the saved pick", page = twoAnswered, msg = Page.TopBarMsg (TopBar.PushTurnedOff device), left = 1, asked = [ changeAsked (Change.Notify { on = False, device = device }) ] }
            , { name = "pressing Send drops the saved pick", page = twoAnswered, msg = send, left = 1, asked = [ sendRequest 1 ] }
            , { name = "the send key drops the saved pick", page = twoAnswered, msg = Page.ThreadsMsg (Threads.SendKeyed "s1"), left = 1, asked = [ sendRequest 1 ] }
            , { name = "pressing Send on a stack answered only by the saved pick drops it and sends nothing", page = loadedWith Nothing [ open "c1", open "c3" ], msg = send, left = 0, asked = [] }
            , { name = "the send key on a stack answered only by the saved pick drops it and sends nothing", page = loadedWith Nothing [ open "c1", open "c3" ], msg = Page.ThreadsMsg (Threads.SendKeyed "s1"), left = 0, asked = [] }
            , { name = "dismissing a session's messages drops the saved pick", page = twoAnswered, msg = Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1"), left = 1, asked = [ changeAsked (Change.Dismiss { session = "s1" }) ] }
            , { name = "marking a feed entry read drops the saved pick", page = twoAnswered, msg = Page.FeedSectionMsg (FeedSection.EntryReadPressed "e1"), left = 1, asked = [ changeAsked (Change.ReadEntry "e1") ] }
            , { name = "closing a tab drops the saved pick", page = withClosable, msg = Page.RemovingMsg (Removing.ClosePressed "s2"), left = 1, asked = [ Requests.closeRequest "page-1" "page-1:1" "s2" ] }
            , { name = "confirming a removal drops the saved pick", page = withClosable, msg = Page.RemovingMsg (Removing.RemoveConfirmed "s2"), left = 1, asked = [ Requests.removeRequest "page-1" "page-1:1" "s2" [] ] }
            , { name = "confirming the removal of a session the board does not hold drops the saved pick", page = withClosable, msg = Page.RemovingMsg (Removing.RemoveConfirmed "s9"), left = 0, asked = [] }
            ]
        )


{-| Neither undo nor a Send with nothing answered takes a scheduler switch back
or sends anything, so only the drop can leave nothing waiting.
-}
pressesWithNothingToSend : Test
pressesWithNothingToSend =
    describe "a press with nothing to send"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        savedModel [ Page.SchedulerPressed True, TestPage.replyFailed "page-0:1" ] row.page
                            |> Expect.all
                                [ waiting 1
                                , \m -> Main.requestsFor m row.msg |> Expect.equal []
                                , apply [ row.msg ] >> waiting 0
                                ]
            )
            [ { name = "the undo key with nothing to undo drops the saved scheduler switch", page = twoAnswered, msg = Page.ThreadsMsg Threads.UndoKeyed }
            , { name = "pressing Send on a stack with nothing answered drops the saved scheduler switch and sends nothing", page = loadedWith Nothing [ open "c1", open "c3" ], msg = send }
            , { name = "the send key on a stack with nothing answered drops the saved scheduler switch and sends nothing", page = loadedWith Nothing [ open "c1", open "c3" ], msg = Page.ThreadsMsg (Threads.SendKeyed "s1") }
            ]
        )


sendOfASavedSend : Test
sendOfASavedSend =
    test "pressing Send again on a stack in a saved Send asks for that Send as the opened page's own change" <|
        \_ ->
            savedModel [ send ] twoAnswered
                |> Expect.all
                    [ \m -> Main.requestsFor m send |> Expect.equal [ sendRequest 1 ]
                    , apply [ send ] >> waiting 1
                    ]


pressesThatDropWithSomethingToSend : Test
pressesThatDropWithSomethingToSend =
    describe "a box that drops the saved pick only with something to send"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        savedPickOn row.page
                            |> apply row.before
                            |> Expect.all
                                [ \m -> Main.requestsFor m row.msg |> Expect.equal row.asked
                                , apply [ row.msg ] >> waiting 1
                                , \m -> Main.unsentWritesFor m row.msg |> List.length |> Expect.equal (List.length row.asked)
                                ]
            )
            [ { name = "submitting a typed message replaces the saved pick", page = onWork, before = [ messagePressed, Page.WorkSectionMsg (WorkSection.MessageTyped "s1" "go on") ], msg = Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1"), asked = [ Requests.messageRequest "page-1" "page-1:1" "s1" "go on" ] }
            , { name = "submitting a blank message keeps the saved pick", page = onWork, before = [ messagePressed, Page.WorkSectionMsg (WorkSection.MessageTyped "s1" "  ") ], msg = Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1"), asked = [] }
            , { name = "submitting a new name replaces the saved pick", page = twoAnswered, before = [ Page.RenameMsg (Rename.RenamePressed "s1" ""), Page.RenameMsg (Rename.RenameTyped "Beads order") ], msg = Page.RenameMsg Rename.RenameSubmitted, asked = [ changeAsked (Change.Rename { session = "s1", name = "Beads order", old = "", project = "" }) ] }
            , { name = "submitting a blank name keeps the saved pick", page = twoAnswered, before = [ Page.RenameMsg (Rename.RenamePressed "s1" ""), Page.RenameMsg (Rename.RenameTyped "  ") ], msg = Page.RenameMsg Rename.RenameSubmitted, asked = [] }
            ]
        )


{-| A page opened from a report saved while the Send of s1, with the answered
cards c1 and c2, was not yet taken; the box of c1 holds the text and the owner
is on c1. The press is read from the drawn page.
-}
pressed : (Page.Model -> Result String Page.Msg) -> String -> (Page.Msg -> Page.Model -> Expectation) -> Expectation
pressed press text want =
    let
        page : Page.Model
        page =
            savedModel [ send ] twoAnswered
                |> apply [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" text) ]
    in
    case press page of
        Ok msg ->
            want msg page

        Err error ->
            Expect.fail error


pressUse : Page.Model -> Result String Page.Msg
pressUse =
    viewing
        >> Query.find [ Selector.id "card-c1" ]
        >> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Use" ] ]
        >> Event.simulate Event.click
        >> Event.toResult


pressEnter : Page.Model -> Result String Page.Msg
pressEnter =
    viewing
        >> Query.find [ Selector.id "card-c1" ]
        >> Query.find [ Selector.tag "textarea" ]
        >> Event.simulate (TestPage.keyDown "Enter" False)
        >> Event.toResult


{-| A page opened from a report of this page, saved while its pick on c3 waited
to be sent again.
-}
savedPickOn : Page.Model -> Page.Model
savedPickOn =
    savedModel [ Page.ThreadsMsg (Threads.AnswerPressed "c3" "8080"), TestPage.replyFailed "page-0:1" ]


{-| How many changes are not yet taken.
-}
waiting : Int -> Page.Model -> Expectation
waiting want model =
    SyncLine.progress model.sync
        |> .count
        |> Expect.equal want


{-| The request for a change on no card, the first the opened page makes.
-}
changeAsked : Change.Action -> Requests.Request
changeAsked action =
    let
        draft : Change.Draft
        draft =
            Change.draft action
    in
    Requests.changeRequest "page-1"
        { id = "page-1:1", card = draft.card, action = draft.action, before = draft.shown, shows = draft.shown }


{-| The Work section, where s1 takes messages.
-}
onWork : Page.Model
onWork =
    let
        running : Snapshot.Running
        running =
            Fixtures.running "s1"

        shown : Snapshot.Snapshot
        shown =
            SyncFixtures.boardOf 1 Nothing [ open "c3" ]
    in
    Main.init { flags | view = "work" }
        |> Tuple.first
        |> apply [ TestPage.boardLoaded { shown | running = [ { running | takesMessages = True } ] } ]


messagePressed : Page.Msg
messagePressed =
    Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "docket")


device : { endpoint : String, p256dh : String, auth : String }
device =
    { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }
