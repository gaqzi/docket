module Page.KeyboardTest exposing (suite)

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (emptyBoard, emptyDetail, emptySession)
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Kit.Scroll as Scroll
import Main
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page as Page
import Page.PageKeys as PageKeys
import Reports.Reporter as Reporter
import Set
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, id, text)
import TestPage exposing (apply, update, viewing)
import Threads.Threads as Threads


suite : Test
suite =
    describe "card keys"
        [ describe "j and k step the focused card's stack in page order"
            (List.map
                (\{ name, focus, key, want } ->
                    test name <|
                        \_ ->
                            press (focusedOn focus) key
                                |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved want)))
                )
                [ { name = "j moves to the next card, a parked one too", focus = "c1", key = "j", want = "c2" }
                , { name = "k moves to the previous card", focus = "c2", key = "k", want = "c1" }
                , { name = "j passes over a sent card to the next shown one", focus = "c2", key = "j", want = "c4" }
                , { name = "k passes over a sent card to the previous shown one", focus = "c4", key = "k", want = "c2" }
                , { name = "j reaches an answered card", focus = "c2", key = "j", want = "c4" }
                , { name = "k on the first card of the stack stays on it", focus = "c1", key = "k", want = "c1" }
                , { name = "j on the last card of the stack stays on it", focus = "c4", key = "j", want = "c4" }
                , { name = "k on a second stack's first card does not enter the stack before", focus = "c5", key = "k", want = "c5" }
                ]
            )
        , describe "a stack is the session, whatever the cards' sources"
            [ test "j on the last card of the first source moves to the next source's card" <|
                \_ ->
                    press (focusedIn twoSources "c2") "j"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c3")))
            , test "k on the first card of the second source moves back to the first source's card" <|
                \_ ->
                    press (focusedIn twoSources "c3") "k"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c2")))
            ]
        , describe "with a focused card that is not shown either key gives the Start here card"
            [ test "j from a sent card" <|
                \_ ->
                    press (focusedOn "c3") "j"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c1")))
            , test "k from a sent card" <|
                \_ ->
                    press (focusedOn "c3") "k"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c1")))
            , test "j from a card whose session is gone" <|
                \_ ->
                    press (focusedOn "gone") "j"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c1")))
            , test "k from a card whose session is gone" <|
                \_ ->
                    press (focusedOn "gone") "k"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c1")))
            ]
        , describe "scrollTarget"
            [ test "an element below the viewport aligns its bottom edge" <|
                \_ ->
                    Scroll.scrollTarget { y = 0, height = 100 } { y = 150, height = 50 }
                        |> Expect.equal (Just 100)
            , test "an element above the viewport aligns its top edge" <|
                \_ ->
                    Scroll.scrollTarget { y = 200, height = 100 } { y = 50, height = 50 }
                        |> Expect.equal (Just 50)
            , test "an element above the viewport never scrolls past the top" <|
                \_ ->
                    Scroll.scrollTarget { y = 200, height = 100 } { y = -20, height = 50 }
                        |> Expect.equal (Just 0)
            , test "an element taller than the viewport, not at its top, aligns its top edge" <|
                \_ ->
                    Scroll.scrollTarget { y = 0, height = 100 } { y = 150, height = 300 }
                        |> Expect.equal (Just 150)
            , test "an element taller than the viewport, already at its top, does not scroll" <|
                \_ ->
                    Scroll.scrollTarget { y = 150, height = 100 } { y = 150, height = 300 }
                        |> Expect.equal Nothing
            , test "an element whose bottom overflows by a fraction scrolls up to the next whole pixel" <|
                \_ ->
                    Scroll.scrollTarget { y = 0, height = 100 } { y = 60.25, height = 50 }
                        |> Expect.equal (Just 11)
            , test "an element inside the viewport does not scroll" <|
                \_ ->
                    Scroll.scrollTarget { y = 100, height = 100 } { y = 120, height = 50 }
                        |> Expect.equal Nothing
            ]
        , describe "with nothing focused either key gives the Start here card"
            [ test "j" <|
                \_ ->
                    press (withCards [ answered "c1", open "c2" ]) "j"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c2")))
            , test "k" <|
                \_ ->
                    press (withCards [ answered "c1", open "c2" ]) "k"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c2")))
            ]
        , describe "the key is ignored"
            (List.map
                (\{ name, event } ->
                    test name <|
                        \_ ->
                            decode (focusedOn "c1") event
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ { name = "in an input", event = keyEvent "j" "INPUT" False noMods }
                , { name = "in a textarea", event = keyEvent "j" "TEXTAREA" False noMods }
                , { name = "in a select", event = keyEvent "k" "SELECT" False noMods }
                , { name = "in a content-editable element", event = keyEvent "j" "DIV" True noMods }
                , { name = "with Ctrl held", event = keyEvent "j" "BODY" False { noMods | ctrl = True } }
                , { name = "with Alt held", event = keyEvent "j" "BODY" False { noMods | alt = True } }
                , { name = "with Meta held", event = keyEvent "k" "BODY" False { noMods | meta = True } }
                , { name = "for a key that moves nothing", event = keyEvent "x" "BODY" False noMods }
                ]
            )
        , test "the key is ignored when there is no card to focus" <|
            \_ ->
                decode TestPage.fresh (keyEvent "j" "BODY" False noMods)
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , describe "a letter picks the option at its index, letters a b c d e f g"
            (List.map
                (\{ name, key, want } ->
                    test name <|
                        \_ ->
                            press (focusedIn (withCards [ withOptions nineOptions "c1" ]) "c1") key
                                |> Expect.equal (Ok (Page.ThreadsMsg (Threads.OptionKeyed "c1" want)))
                )
                [ { name = "a is the first option", key = "a", want = "o1" }
                , { name = "b is the second option", key = "b", want = "o2" }
                , { name = "c is the third option", key = "c", want = "o3" }
                , { name = "d is the fourth option", key = "d", want = "o4" }
                , { name = "e is the fifth option", key = "e", want = "o5" }
                , { name = "f is the sixth option", key = "f", want = "o6" }
                , { name = "g is the seventh option", key = "g", want = "o7" }
                ]
            )
        , describe "a letter picks nothing"
            (List.map
                (\{ name, model, key } ->
                    test name <|
                        \_ ->
                            press model key
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ { name = "past the card's last option", model = focusedOn "c1", key = "c" }
                , { name = "i, past the seventh option of a card with nine", model = focusedIn (withCards [ withOptions nineOptions "c1" ]) "c1", key = "i" }
                , { name = "m, past the seventh option of a card with nine", model = focusedIn (withCards [ withOptions nineOptions "c1" ]) "c1", key = "m" }
                , { name = "n, past the seventh option of a card with nine", model = focusedIn (withCards [ withOptions nineOptions "c1" ]) "c1", key = "n" }
                , { name = "when the key is not a letter", model = focusedOn "c1", key = "1" }
                , { name = "when the focused card is not shown", model = focusedOn "c3", key = "a" }
                , { name = "when nothing is focused", model = boarded, key = "a" }
                ]
            )
        , describe "a letter is ignored"
            (List.map
                (\{ name, event } ->
                    test name <|
                        \_ ->
                            decode (focusedOn "c1") event
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ { name = "in an input", event = keyEvent "a" "INPUT" False noMods }
                , { name = "in a textarea", event = keyEvent "a" "TEXTAREA" False noMods }
                , { name = "in a select", event = keyEvent "a" "SELECT" False noMods }
                , { name = "in a content-editable element", event = keyEvent "a" "DIV" True noMods }
                , { name = "with Ctrl held", event = keyEvent "a" "BODY" False { noMods | ctrl = True } }
                , { name = "with Alt held", event = keyEvent "a" "BODY" False { noMods | alt = True } }
                , { name = "with Meta held", event = keyEvent "a" "BODY" False { noMods | meta = True } }
                ]
            )
        , describe "p parks the focused card"
            [ test "gives ParkKeyed for the focused card" <|
                \_ ->
                    press (focusedOn "c1") "p"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.ParkKeyed "c1")))
            , test "gives ParkKeyed for an answered focused card" <|
                \_ ->
                    press (focusedOn "c4") "p"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.ParkKeyed "c4")))
            , test "does nothing when nothing is focused" <|
                \_ ->
                    press boarded "p"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , describe "is ignored"
                (List.map
                    (\{ name, event } ->
                        test name <|
                            \_ ->
                                decode (focusedOn "c1") event
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ { name = "in an input", event = keyEvent "p" "INPUT" False noMods }
                    , { name = "in a textarea", event = keyEvent "p" "TEXTAREA" False noMods }
                    , { name = "in a content-editable element", event = keyEvent "p" "DIV" True noMods }
                    , { name = "with Ctrl held", event = keyEvent "p" "BODY" False { noMods | ctrl = True } }
                    , { name = "with Alt held", event = keyEvent "p" "BODY" False { noMods | alt = True } }
                    , { name = "with Meta held", event = keyEvent "p" "BODY" False { noMods | meta = True } }
                    ]
                )
            ]
        , describe "ParkKeyed"
            [ test "focuses the next card in the stack" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.ParkKeyed "c1")) (focusedOn "c1")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c2"))
            , test "keeps focus on the stack's last card" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.ParkKeyed "c4")) (focusedOn "c4")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c4"))
            , test "makes the request for putting the card off" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.ParkKeyed "c1"))
                        |> Expect.equal [ Requests.laterRequest (focusedOn "c1").page "page-1:1" "c1" ]
            , test "makes the request for putting an answered card off" <|
                \_ ->
                    Main.requestsFor (focusedOn "c4") (Page.ThreadsMsg (Threads.ParkKeyed "c4"))
                        |> Expect.equal [ Requests.laterRequest (focusedOn "c4").page "page-1:1" "c4" ]
            ]
        , describe "u undoes the last change"
            [ test "gives UndoKeyed for a focused card" <|
                \_ ->
                    press (focusedOn "c1") "u"
                        |> Expect.equal (Ok (Page.ThreadsMsg Threads.UndoKeyed))
            , test "gives UndoKeyed when nothing is focused" <|
                \_ ->
                    press boarded "u"
                        |> Expect.equal (Ok (Page.ThreadsMsg Threads.UndoKeyed))
            , describe "is ignored"
                (List.map
                    (\{ name, event } ->
                        test name <|
                            \_ ->
                                decode (focusedOn "c1") event
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ { name = "in an input", event = keyEvent "u" "INPUT" False noMods }
                    , { name = "in a textarea", event = keyEvent "u" "TEXTAREA" False noMods }
                    , { name = "in a content-editable element", event = keyEvent "u" "DIV" True noMods }
                    , { name = "with Ctrl held", event = keyEvent "u" "BODY" False { noMods | ctrl = True } }
                    , { name = "with Alt held", event = keyEvent "u" "BODY" False { noMods | alt = True } }
                    , { name = "with Meta held", event = keyEvent "u" "BODY" False { noMods | meta = True } }
                    ]
                )
            ]
        , describe "UndoKeyed"
            [ test "makes the request for undoing the board's last change" <|
                \_ ->
                    Main.requestsFor (undoable "c2" (focusedOn "c1")) (Page.ThreadsMsg Threads.UndoKeyed)
                        |> Expect.equal [ Requests.undoRequest "page-1" "page-1:1" "c2" ]
            , test "keeps the focus where it is with nothing to undo" <|
                \_ ->
                    update (Page.ThreadsMsg Threads.UndoKeyed) (focusedOn "c2")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c2"))
            , test "focuses the card undone and ends typing" <|
                \_ ->
                    update (Page.ThreadsMsg Threads.UndoKeyed) (undoable "c2" (typingIn "c1"))
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c2", Nothing ))
            ]
        , describe "Shift+S sends the focused card's stack"
            [ test "gives SendKeyed with the session of a focused card whose stack has an answered card" <|
                \_ ->
                    pressShifted (focusedOn "c1") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s1")))
            , test "gives SendKeyed when the focused card is itself the answered one" <|
                \_ ->
                    pressShifted (focusedOn "c4") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s1")))
            , test "gives SendKeyed when the focused card is parked and another in its stack is answered" <|
                \_ ->
                    pressShifted (focusedIn stacked "c5") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s3")))
            , test "gives SendKeyed for a stack of two sources" <|
                \_ ->
                    pressShifted (focusedIn answeredTwoSources "c2") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s1")))
            , test "gives SendKeyed for the focused card's stack, not another stack's" <|
                \_ ->
                    pressShifted (focusedIn stacked "c4") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s3")))
            , test "does nothing when the focused card's stack has nothing answered" <|
                \_ ->
                    pressShifted (focusedOn "c5") "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing when the stack has only parked and sent cards" <|
                \_ ->
                    pressShifted (focusedIn stacked "c2") "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "gives SendKeyed for a stack whose only answer is still queued" <|
                \_ ->
                    pressShifted (focusedIn (apply [ Page.ThreadsMsg (Threads.AnswerPressed "c5" "8080") ] boarded) "c5") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s2")))
            , test "does nothing when the stack's only answer has a queued Later" <|
                \_ ->
                    pressShifted (focusedIn (apply [ Page.ThreadsMsg (Threads.LaterPressed "c4") ] boarded) "c1") "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing while the stack's Send is pending" <|
                \_ ->
                    pressShifted (apply [ Page.ThreadsMsg (Threads.SendPressed "s1") ] (focusedOn "c1")) "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing once the stack's Send has landed and left nothing answered" <|
                \_ ->
                    pressShifted (focusedIn (apply [ Page.ThreadsMsg (Threads.SendPressed "s1"), TestPage.replyLanded "page-1:1" 2 ] boarded) "c1") "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing when nothing is focused" <|
                \_ ->
                    pressShifted boarded "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing when the focused card is not shown" <|
                \_ ->
                    pressShifted (focusedOn "c3") "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "gives SendKeyed for the session of the focused card when two sessions have answered cards" <|
                \_ ->
                    pressShifted (focusedIn answeredInTwoSessions "c3") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s2")))
            , test "gives SendKeyed for the first session when focused there with two answered" <|
                \_ ->
                    pressShifted (focusedIn answeredInTwoSessions "c1") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s1")))
            , test "S without Shift held, as a bare s under Caps Lock, does nothing" <|
                \_ ->
                    press (focusedOn "c1") "S"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "s with Shift held, as Shift+S under Caps Lock, sends" <|
                \_ ->
                    pressShifted (focusedOn "c1") "s"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s1")))
            , test "s without Shift does nothing" <|
                \_ ->
                    press (focusedOn "c1") "s"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "s without Shift picks no option, even of a card with nine" <|
                \_ ->
                    press (focusedIn (withCards [ withOptions nineOptions "c1", answered "c2" ]) "c1") "s"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , describe "is ignored"
                (List.map
                    (\{ name, event } ->
                        test name <|
                            \_ ->
                                decode (focusedOn "c1") event
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ { name = "in an input", event = keyEvent "S" "INPUT" False shifted }
                    , { name = "in a textarea", event = keyEvent "S" "TEXTAREA" False shifted }
                    , { name = "in a content-editable element", event = keyEvent "S" "DIV" True shifted }
                    , { name = "with Ctrl held", event = keyEvent "S" "BODY" False { shifted | ctrl = True } }
                    , { name = "with Alt held", event = keyEvent "S" "BODY" False { shifted | alt = True } }
                    , { name = "with Meta held", event = keyEvent "S" "BODY" False { shifted | meta = True } }
                    ]
                )
            ]
        , describe "SendKeyed"
            [ test "makes the same request as the Send button" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.SendKeyed "s1"))
                        |> Expect.equal (Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.SendPressed "s1")))
            , test "makes the request for sending the session" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.SendKeyed "s1"))
                        |> Expect.equal [ Requests.sendRequest (focusedOn "c1").page "page-1:1" "s1" ]
            , test "ends typing in an answered card it moves on from" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.SendKeyed "s1")) (typingIn "c4")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c1", Nothing ))
            ]
        , describe "Shift+D opens the focused card's details"
            [ test "gives DetailsKeyed for a focused card with details" <|
                \_ ->
                    pressShifted (focusedIn detailed "c1") "D"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.DetailsKeyed "c1")))
            , test "gives DetailsKeyed for a parked focused card with details" <|
                \_ ->
                    pressShifted (focusedIn detailed "c2") "D"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.DetailsKeyed "c2")))
            , test "gives DetailsKeyed for an answered focused card with details" <|
                \_ ->
                    pressShifted (focusedIn detailed "c4") "D"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.DetailsKeyed "c4")))
            , test "gives DetailsKeyed for a focused card in a session of two sources" <|
                \_ ->
                    pressShifted (focusedIn detailedTwoSources "c3") "D"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.DetailsKeyed "c3")))
            , test "does nothing when nothing is focused" <|
                \_ ->
                    pressShifted detailed "D"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing on a focused card without details" <|
                \_ ->
                    pressShifted (focusedIn detailed "c5") "D"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "does nothing on a focused card that is not shown" <|
                \_ ->
                    pressShifted (focusedIn detailed "c3") "D"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "gives DetailsKeyed for a lower case d with Shift held, as under Caps Lock" <|
                \_ ->
                    pressShifted (focusedIn detailed "c1") "d"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.DetailsKeyed "c1")))
            , test "plain d gives no DetailsKeyed" <|
                \_ ->
                    press (focusedIn detailed "c1") "d"
                        |> Expect.notEqual (Ok (Page.ThreadsMsg (Threads.DetailsKeyed "c1")))
            , describe "is ignored"
                (List.map
                    (\{ name, event } ->
                        test name <|
                            \_ ->
                                decode (focusedIn detailed "c1") event
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ { name = "in an input", event = keyEvent "D" "INPUT" False shifted }
                    , { name = "in a textarea", event = keyEvent "D" "TEXTAREA" False shifted }
                    , { name = "in a select", event = keyEvent "D" "SELECT" False shifted }
                    , { name = "in a content-editable element", event = keyEvent "D" "DIV" True shifted }
                    , { name = "with Ctrl held", event = keyEvent "D" "BODY" False { shifted | ctrl = True } }
                    , { name = "with Alt held", event = keyEvent "D" "BODY" False { shifted | alt = True } }
                    , { name = "with Meta held", event = keyEvent "D" "BODY" False { shifted | meta = True } }
                    ]
                )
            ]
        , describe "Shift and an option's letter shows that option's details"
            (List.map
                (\{ name, model, focus, key, mods, want } ->
                    test name <|
                        \_ ->
                            decode (focusedIn model focus) (keyEvent key "BODY" False mods)
                                |> Expect.equal want
                )
                [ { name = "Shift+C gives OptionDetailsKeyed with the third option"
                  , model = optionDetailed
                  , focus = "c1"
                  , key = "C"
                  , mods = shifted
                  , want = Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3"))
                  }
                , { name = "Shift+A gives it for the first option"
                  , model = optionDetailed
                  , focus = "c1"
                  , key = "A"
                  , mods = shifted
                  , want = Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o1"))
                  }
                , { name = "a lower case c with Shift held, as under Caps Lock, gives it"
                  , model = optionDetailed
                  , focus = "c1"
                  , key = "c"
                  , mods = shifted
                  , want = Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3"))
                  }
                , { name = "an answered focused card gives it"
                  , model = optionDetailed
                  , focus = "c4"
                  , key = "C"
                  , mods = shifted
                  , want = Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c4" "o3"))
                  }
                , { name = "a parked focused card gives it"
                  , model = optionDetailed
                  , focus = "c2"
                  , key = "C"
                  , mods = shifted
                  , want = Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c2" "o3"))
                  }
                , { name = "a focused card in a session of two sources gives it"
                  , model = optionDetailedTwoSources
                  , focus = "c3"
                  , key = "C"
                  , mods = shifted
                  , want = Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c3" "o3"))
                  }
                ]
            )
        , describe "Shift and a letter shows nothing"
            (List.map
                (\{ name, model, focus, key } ->
                    test name <|
                        \_ ->
                            decode (focusedIn model focus) (keyEvent key "BODY" False shifted)
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ { name = "Shift+B when no detail is for the second option", model = optionDetailed, focus = "c1", key = "B" }
                , { name = "Shift+E when the only details are for other options", model = optionDetailed, focus = "c1", key = "E" }
                , { name = "Shift+I, past the seventh option", model = optionDetailed, focus = "c1", key = "I" }
                , { name = "Shift+M, past the seventh option", model = optionDetailed, focus = "c1", key = "M" }
                , { name = "Shift+N, past the seventh option", model = optionDetailed, focus = "c1", key = "N" }
                , { name = "Shift+C on a card with details none of which names an option", model = detailed, focus = "c1", key = "C" }
                , { name = "Shift+C past the card's last option, though a detail names it", model = optionDetailed, focus = "c5", key = "C" }
                , { name = "Shift+C on a card with no details", model = optionDetailed, focus = "c6", key = "C" }
                , { name = "Shift+1, not a letter", model = optionDetailed, focus = "c1", key = "1" }
                , { name = "Shift+C when the focused card is not shown", model = optionDetailed, focus = "c3", key = "C" }
                ]
            )
        , describe "Shift+C does not pick and c does not show details"
            [ test "Shift+C is no OptionKeyed" <|
                \_ ->
                    pressShifted (focusedIn optionDetailed "c1") "C"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")))
            , test "Shift+B on an option without details picks nothing either" <|
                \_ ->
                    pressShifted (focusedIn optionDetailed "c1") "B"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , test "c alone still picks" <|
                \_ ->
                    press (focusedIn optionDetailed "c1") "c"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.OptionKeyed "c1" "o3")))
            , test "Shift+S still sends, though a card option's detail exists" <|
                \_ ->
                    pressShifted (focusedIn optionDetailed "c1") "S"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed "s1")))
            , test "does nothing when nothing is focused" <|
                \_ ->
                    pressShifted optionDetailed "C"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , describe "is ignored"
                (List.map
                    (\{ name, event } ->
                        test name <|
                            \_ ->
                                decode (focusedIn optionDetailed "c1") event
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ { name = "in an input", event = keyEvent "C" "INPUT" False shifted }
                    , { name = "in a textarea", event = keyEvent "C" "TEXTAREA" False shifted }
                    , { name = "in a select", event = keyEvent "C" "SELECT" False shifted }
                    , { name = "in a content-editable element", event = keyEvent "C" "DIV" True shifted }
                    , { name = "with Ctrl held", event = keyEvent "C" "BODY" False { shifted | ctrl = True } }
                    , { name = "with Alt held", event = keyEvent "C" "BODY" False { shifted | alt = True } }
                    , { name = "with Meta held", event = keyEvent "C" "BODY" False { shifted | meta = True } }
                    ]
                )
            ]
        , describe "OptionDetailsKeyed shows, switches and closes the box"
            (List.map
                (\c ->
                    test c.name <|
                        \_ ->
                            Main.update c.msg c.model
                                |> optionDetailsAndScrolls
                                |> Expect.equal ( c.optionDetails, c.scrolls )
                )
                [ { name = "shows the option's details on the card and scrolls to it"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")
                  , model = focusedIn optionDetailed "c1"
                  , optionDetails = Dict.fromList [ ( "c1", "o3" ) ]
                  , scrolls = True
                  }
                , { name = "the same option again closes the box and does not scroll"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")
                  , model = optionShown "c1" "o3" (focusedIn optionDetailed "c1")
                  , optionDetails = Dict.empty
                  , scrolls = False
                  }
                , { name = "another option switches the box to it and scrolls"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o1")
                  , model = optionShown "c1" "o3" (focusedIn optionDetailed "c1")
                  , optionDetails = Dict.fromList [ ( "c1", "o1" ) ]
                  , scrolls = True
                  }
                , { name = "opening leaves another card's box alone"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c2" "o3")
                  , model = optionShown "c1" "o3" (focusedIn optionDetailed "c2")
                  , optionDetails = Dict.fromList [ ( "c1", "o3" ), ( "c2", "o3" ) ]
                  , scrolls = True
                  }
                , { name = "closing leaves another card's box alone"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")
                  , model = optionShown "c2" "o1" (optionShown "c1" "o3" (focusedIn optionDetailed "c1"))
                  , optionDetails = Dict.fromList [ ( "c2", "o1" ) ]
                  , scrolls = False
                  }
                ]
            )
        , describe "OptionDetailsKeyed leaves the rest alone"
            [ test "keeps the focus where it was and picks nothing" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")) (focusedIn optionDetailed "c1")
                        |> Expect.all
                            [ focusedCard >> Expect.equal (Ok (Just "c1"))
                            , \m -> Main.requestsFor m (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")) |> Expect.equal []
                            , .board >> Expect.equal (focusedIn optionDetailed "c1").board
                            ]
            , test "leaves the card's details open state alone" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")) (opened [ ( "c1", "Plain" ) ] (focusedIn optionDetailed "c1"))
                        |> .threads
                        |> .open
                        |> Expect.equal (Set.singleton ( "c1", "Plain" ))
            ]
        , describe "DetailToggled holds the detail open or closed"
            (List.map
                (\c ->
                    test c.name <|
                        \_ ->
                            Main.update c.msg c.model
                                |> openAndScrolls
                                |> Expect.equal ( c.open, c.scrolls )
                )
                [ { name = "a detail the model did not hold open is held open and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , model = focusedIn detailed "c1"
                  , open = Set.singleton ( "c1", "Today" )
                  , scrolls = True
                  }
                , { name = "a second detail of the card is held open too and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , model = opened [ ( "c1", "Later" ) ] (focusedIn detailed "c1")
                  , open = Set.fromList [ ( "c1", "Today" ), ( "c1", "Later" ) ]
                  , scrolls = True
                  }
                , { name = "a detail the model already held open, as drawn after S-d, a redraw or a restored report, does not scroll"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , model = opened [ ( "c1", "Today" ) ] (focusedIn detailed "c1")
                  , open = Set.singleton ( "c1", "Today" )
                  , scrolls = False
                  }
                , { name = "a closed detail is no longer held open and does not scroll"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" False)
                  , model = opened [ ( "c1", "Today" ) ] (focusedIn detailed "c1")
                  , open = Set.empty
                  , scrolls = False
                  }
                ]
            )
        , describe "DetailsKeyed opens and closes all of the card's details"
            (List.map
                (\c ->
                    test c.name <|
                        \_ ->
                            Main.update c.msg c.model
                                |> openAndScrolls
                                |> Expect.equal ( c.open, c.scrolls )
                )
                [ { name = "opens all of the card's details when none is open, and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = focusedIn detailed "c1"
                  , open = Set.fromList [ ( "c1", "Today" ), ( "c1", "Later" ) ]
                  , scrolls = True
                  }
                , { name = "opens the details of every option and the plain ones, and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = focusedIn optionDetailed "c1"
                  , open = Set.fromList [ ( "c1", "Why o3" ), ( "c1", "Why o1" ), ( "c1", "Plain" ) ]
                  , scrolls = True
                  }
                , { name = "opens the rest when some are open, and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = opened [ ( "c1", "Today" ) ] (focusedIn detailed "c1")
                  , open = Set.fromList [ ( "c1", "Today" ), ( "c1", "Later" ) ]
                  , scrolls = True
                  }
                , { name = "closes all of the card's details when all are open, and does not scroll"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = opened [ ( "c1", "Today" ), ( "c1", "Later" ) ] (focusedIn detailed "c1")
                  , open = Set.empty
                  , scrolls = False
                  }
                , { name = "leaves another card's open details alone when opening"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = opened [ ( "c2", "Today" ) ] (focusedIn detailed "c1")
                  , open = Set.fromList [ ( "c1", "Today" ), ( "c1", "Later" ), ( "c2", "Today" ) ]
                  , scrolls = True
                  }
                , { name = "leaves another card's open details alone when closing"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = opened [ ( "c1", "Today" ), ( "c1", "Later" ), ( "c2", "Today" ) ] (focusedIn detailed "c1")
                  , open = Set.singleton ( "c2", "Today" )
                  , scrolls = False
                  }
                , { name = "opens the details of a parked card, and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c2")
                  , model = focusedIn detailed "c2"
                  , open = Set.singleton ( "c2", "Today" )
                  , scrolls = True
                  }
                , { name = "opens the details of an answered card, and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c4")
                  , model = focusedIn detailed "c4"
                  , open = Set.singleton ( "c4", "Today" )
                  , scrolls = True
                  }
                , { name = "opens the details of a card in a session of two sources, and scrolls"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c3")
                  , model = focusedIn detailedTwoSources "c3"
                  , open = Set.singleton ( "c3", "Today" )
                  , scrolls = True
                  }
                ]
            )
        , describe "DetailsKeyed"
            [ test "keeps the focus where it was" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.DetailsKeyed "c1")) (focusedIn detailed "c1")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c1"))
            , test "makes no request" <|
                \_ ->
                    Main.requestsFor (focusedIn detailed "c1") (Page.ThreadsMsg (Threads.DetailsKeyed "c1"))
                        |> Expect.equal []
            ]
        , describe "openedDetails gives the element ids of the details a message opened"
            (List.map
                (\c ->
                    test c.name <|
                        \_ ->
                            TestPage.openedDetails c.msg c.model
                                |> Expect.equal c.want
                )
                [ { name = "a click on a summary opens that detail"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Later" True)
                  , model = focusedIn detailed "c1"
                  , want = [ "detail-c1-1" ]
                  }
                , { name = "a detail drawn open, which the model already held open, opens none"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , model = opened [ ( "c1", "Today" ) ] (focusedIn detailed "c1")
                  , want = []
                  }
                , { name = "a click that closes a detail opens none"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" False)
                  , model = opened [ ( "c1", "Today" ) ] (focusedIn detailed "c1")
                  , want = []
                  }
                , { name = "details opened by key are all given, in the page's order"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = focusedIn optionDetailed "c1"
                  , want = [ "detail-c1-0", "detail-c1-1", "detail-c1-2" ]
                  }
                , { name = "details opened by key leave out the one already open"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = opened [ ( "c1", "Why o3" ) ] (focusedIn optionDetailed "c1")
                  , want = [ "detail-c1-1", "detail-c1-2" ]
                  }
                , { name = "details closed by key open none"
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , model = opened [ ( "c1", "Today" ), ( "c1", "Later" ) ] (focusedIn detailed "c1")
                  , want = []
                  }
                , { name = "two details with the same title open together"
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , model = focusedIn sameTitled "c1"
                  , want = [ "detail-c1-0", "detail-c1-1" ]
                  }
                , { name = "an option's details opened by key are its box"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")
                  , model = focusedIn optionDetailed "c1"
                  , want = [ "option-details-c1" ]
                  }
                , { name = "another option's key, while a box is open, opens that option's box"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o1")
                  , model = optionShown "c1" "o3" (focusedIn optionDetailed "c1")
                  , want = [ "option-details-c1" ]
                  }
                , { name = "an option's details closed by key open none"
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3")
                  , model = optionShown "c1" "o3" (focusedIn optionDetailed "c1")
                  , want = []
                  }
                ]
            )
        , describe "openedScrollTarget, in a reading space 600 high that shows the page from 1000"
            (List.map
                (\c ->
                    test c.name <|
                        \_ ->
                            Scroll.openedScrollTarget { y = 1000, height = 600 } (spanning c.card) (List.map spanning c.details)
                                |> Expect.equal c.want
                )
                [ { name = "the card fits and its end is out of view, so its end is brought in"
                  , card = ( 1200, 1700 )
                  , details = [ ( 1500, 1700 ) ]
                  , want = Just 1100
                  }
                , { name = "the card fits exactly, so it is shown whole"
                  , card = ( 1050, 1650 )
                  , details = [ ( 1400, 1650 ) ]
                  , want = Just 1050
                  }
                , { name = "the card fits and is in view, so the page stays"
                  , card = ( 1100, 1500 )
                  , details = [ ( 1300, 1500 ) ]
                  , want = Nothing
                  }
                , { name = "the card fits and its start is above, so its start is brought in"
                  , card = ( 900, 1400 )
                  , details = [ ( 1200, 1400 ) ]
                  , want = Just 900
                  }
                , { name = "the card is one pixel too tall and the detail fits, so the detail's end is brought in"
                  , card = ( 1050, 1651 )
                  , details = [ ( 1400, 1651 ) ]
                  , want = Just 1051
                  }
                , { name = "the card is too tall and the detail's end is out, so the page moves only until the detail is whole"
                  , card = ( 400, 1900 )
                  , details = [ ( 1500, 1800 ) ]
                  , want = Just 1200
                  }
                , { name = "the card is too tall and the detail fits but starts above, so its start is brought in"
                  , card = ( 400, 1900 )
                  , details = [ ( 700, 900 ) ]
                  , want = Just 700
                  }
                , { name = "the card is too tall and the detail is in view, so the page stays"
                  , card = ( 400, 1900 )
                  , details = [ ( 1100, 1300 ) ]
                  , want = Nothing
                  }
                , { name = "the detail fits exactly, so it is shown whole"
                  , card = ( 400, 2100 )
                  , details = [ ( 1450, 2050 ) ]
                  , want = Just 1450
                  }
                , { name = "the detail is one pixel too long, so it is shown from its start"
                  , card = ( 400, 2100 )
                  , details = [ ( 1450, 2051 ) ]
                  , want = Just 1450
                  }
                , { name = "the detail is much too long, so it is shown from its start"
                  , card = ( 400, 3500 )
                  , details = [ ( 1500, 3500 ) ]
                  , want = Just 1500
                  }
                , { name = "several details count as one block, from the first one's top to the last one's bottom"
                  , card = ( 400, 2500 )
                  , details = [ ( 1300, 1500 ), ( 2000, 2100 ) ]
                  , want = Just 1300
                  }
                ]
            )
        , describe "OptionKeyed"
            [ test "focuses the next card in the stack" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080")) (focusedOn "c1")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c2"))
            , test "keeps focus on the stack's last card" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.OptionKeyed "c4" "8080")) (focusedOn "c4")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c4"))
            , test "moves focus past a card that is not shown" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.OptionKeyed "c2" "8080")) (focusedOn "c2")
                        |> focusedCard
                        |> Expect.equal (Ok (Just "c4"))
            , test "makes the request AnswerPressed makes" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090"))
                        |> Expect.equal (Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090")))
            , test "makes a request" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090"))
                        |> List.length
                        |> Expect.equal 1
            ]
        , describe "a pick made with the mouse moves on from the card clicked"
            (List.map
                (\{ name, before, msg, want } ->
                    test name <|
                        \_ ->
                            clicked before msg
                                |> Expect.equal want
                )
                [ { name = "an option on the focused card moves focus to the next card"
                  , before = focusedIn threeOpen "c1"
                  , msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round each line")
                  , want = { sent = [ Requests.answerRequest "page-1" "page-1:1" "c1" "Round each line" ], focused = Just "c2", typing = Nothing, typed = "" }
                  }
                , { name = "park on the focused card moves focus to the next card"
                  , before = focusedIn threeOpen "c1"
                  , msg = Page.ThreadsMsg (Threads.LaterPressed "c1")
                  , want = { sent = [ Requests.laterRequest "page-1" "page-1:1" "c1" ], focused = Just "c2", typing = Nothing, typed = "" }
                  }
                , { name = "Use with typed text moves focus to the next card and empties the field"
                  , before = typedOnThreeOpen "c1" "Five years of hand-written SQL"
                  , msg = Page.ThreadsMsg (Threads.TypedUsed "c1")
                  , want = { sent = [ Requests.answerRequest "page-1" "page-1:1" "c1" "Five years of hand-written SQL" ], focused = Just "c2", typing = Nothing, typed = "" }
                  }
                , { name = "Use with an empty field ends typing and stays on the card"
                  , before = typedOnThreeOpen "c1" ""
                  , msg = Page.ThreadsMsg (Threads.TypedUsed "c1")
                  , want = { sent = [], focused = Just "c1", typing = Nothing, typed = "" }
                  }
                , { name = "Use with a field of spaces ends typing and stays on the card"
                  , before = typedOnThreeOpen "c1" "   "
                  , msg = Page.ThreadsMsg (Threads.TypedUsed "c1")
                  , want = { sent = [], focused = Just "c1", typing = Nothing, typed = "" }
                  }
                , { name = "an option on the stack's last card keeps focus there"
                  , before = focusedIn threeOpen "c3"
                  , msg = Page.ThreadsMsg (Threads.AnswerPressed "c3" "Retry 3 times, then flag")
                  , want = { sent = [ Requests.answerRequest "page-1" "page-1:1" "c3" "Retry 3 times, then flag" ], focused = Just "c3", typing = Nothing, typed = "" }
                  }
                , { name = "an option on a card that is not focused moves on from the card clicked"
                  , before = focusedIn threeOpen "c1"
                  , msg = Page.ThreadsMsg (Threads.AnswerPressed "c2" "Retry 3 times, then flag")
                  , want = { sent = [ Requests.answerRequest "page-1" "page-1:1" "c2" "Retry 3 times, then flag" ], focused = Just "c3", typing = Nothing, typed = "" }
                  }
                ]
            )
        , describe "a click pick leaves the page as the key pick for the same card does"
            (List.map
                (\{ name, before, click, key } ->
                    test name <|
                        \_ ->
                            movedBy before click
                                |> Expect.equal (movedBy before key)
                )
                [ { name = "an option, as its number key"
                  , before = focusedIn threeOpen "c1"
                  , click = Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080")
                  , key = Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080")
                  }
                , { name = "park, as its key"
                  , before = focusedIn threeOpen "c1"
                  , click = Page.ThreadsMsg (Threads.LaterPressed "c1")
                  , key = Page.ThreadsMsg (Threads.ParkKeyed "c1")
                  }
                , { name = "Use, as Enter in the field"
                  , before = typedOnThreeOpen "c1" "Ledger"
                  , click = Page.ThreadsMsg (Threads.TypedUsed "c1")
                  , key = Page.ThreadsMsg (Threads.TypedKeyed "c1")
                  }
                , { name = "Use on the stack's last card, as Enter in the field"
                  , before = typedOnThreeOpen "c3" "Ledger"
                  , click = Page.ThreadsMsg (Threads.TypedUsed "c3")
                  , key = Page.ThreadsMsg (Threads.TypedKeyed "c3")
                  }
                ]
            )
        , describe "t types in the focused card's field"
            [ test "gives TypeKeyed for the focused card" <|
                \_ ->
                    press (focusedOn "c1") "t"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.TypeKeyed "c1")))
            , test "gives TypeKeyed for an answered focused card" <|
                \_ ->
                    press (focusedOn "c4") "t"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.TypeKeyed "c4")))
            , test "gives TypeKeyed for a parked focused card" <|
                \_ ->
                    press (focusedOn "c2") "t"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.TypeKeyed "c2")))
            , test "gives TypeKeyed for a card in a session's second source" <|
                \_ ->
                    press (focusedIn twoSources "c3") "t"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.TypeKeyed "c3")))
            , test "does nothing when nothing is focused" <|
                \_ ->
                    press boarded "t"
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            , describe "is ignored"
                (List.map
                    (\{ name, event } ->
                        test name <|
                            \_ ->
                                decode (focusedOn "c1") event
                                    |> Result.toMaybe
                                    |> Expect.equal Nothing
                    )
                    [ { name = "in an input", event = keyEvent "t" "INPUT" False noMods }
                    , { name = "in a textarea", event = keyEvent "t" "TEXTAREA" False noMods }
                    , { name = "in a select", event = keyEvent "t" "SELECT" False noMods }
                    , { name = "in a content-editable element", event = keyEvent "t" "DIV" True noMods }
                    , { name = "with Ctrl held", event = keyEvent "t" "BODY" False { noMods | ctrl = True } }
                    , { name = "with Alt held", event = keyEvent "t" "BODY" False { noMods | alt = True } }
                    , { name = "with Meta held", event = keyEvent "t" "BODY" False { noMods | meta = True } }
                    ]
                )
            ]
        , describe "Escape leaves the field"
            (List.map
                (\{ name, model, tagName, mods, expected } ->
                    test name <|
                        \_ ->
                            decode model (keyEvent "Escape" tagName False mods)
                                |> Result.toMaybe
                                |> Expect.equal expected
                )
                [ { name = "gives TypingLeft for the card being typed in", model = typingIn "c1", tagName = "BODY", mods = noMods, expected = Just (Page.ThreadsMsg (Threads.TypingLeft "c1")) }
                , { name = "gives nothing when no field is being typed in", model = focusedOn "c1", tagName = "BODY", mods = noMods, expected = Nothing }
                , { name = "gives TypingLeft although the event comes from the field", model = typingIn "c1", tagName = "INPUT", mods = noMods, expected = Just (Page.ThreadsMsg (Threads.TypingLeft "c1")) }
                , { name = "gives TypingLeft with a bead and the Report window open", model = typingWithBeadAndReport "c1", tagName = "TEXTAREA", mods = noMods, expected = Just (Page.ThreadsMsg (Threads.TypingLeft "c1")) }
                , { name = "gives nothing with Ctrl held", model = typingIn "c1", tagName = "INPUT", mods = { noMods | ctrl = True }, expected = Nothing }
                , { name = "gives nothing with Alt held", model = typingIn "c1", tagName = "INPUT", mods = { noMods | alt = True }, expected = Nothing }
                , { name = "gives nothing with Meta held", model = typingIn "c1", tagName = "INPUT", mods = { noMods | meta = True }, expected = Nothing }
                ]
            )
        , describe "TypeKeyed"
            [ test "focuses the card and starts typing in it" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypeKeyed "c1")) (focusedOn "c1")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c1", Just "c1" ))
            , test "starts typing in an answered card" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypeKeyed "c4")) (focusedOn "c4")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c4", Just "c4" ))
            , test "starts typing in a card of a second source" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypeKeyed "c3")) (focusedIn twoSources "c3")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c3", Just "c3" ))
            , test "makes no request" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.TypeKeyed "c1"))
                        |> Expect.equal []
            ]
        , describe "what t, the typed answer and the box taking the cursor put in the box, and where the cursor is"
            (List.map
                (\{ name, before, msg, want, typing } ->
                    test name <|
                        \_ ->
                            let
                                after : Page.Model
                                after =
                                    apply [ msg ] before
                            in
                            { typed = after.threads.typed, focused = TestPage.focusedThread after, typing = after.threads.typing }
                                |> Expect.equal { typed = Dict.fromList want, focused = Just "c1", typing = typing }
                )
                [ { name = "t puts the typed answer in a box with nothing typed"
                  , before = ledgerAnswered
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = [ ( "c1", ledger ) ]
                  , typing = Just "c1"
                  }
                , { name = "the box taking the cursor puts the typed answer in it"
                  , before = ledgerAnswered
                  , msg = Page.ThreadsMsg (Threads.FieldFocused "c1")
                  , want = [ ( "c1", ledger ) ]
                  , typing = Just "c1"
                  }
                , { name = "a tap on the typed answer puts it in the box"
                  , before = ledgerAnswered
                  , msg = Page.ThreadsMsg (Threads.TypedAnswerPressed "c1")
                  , want = [ ( "c1", ledger ) ]
                  , typing = Just "c1"
                  }
                , { name = "t puts in an answer still waiting to be sent, over the board's"
                  , before = apply [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" "Port 8080"), Page.ThreadsMsg (Threads.TypedKeyed "c1") ] ledgerAnswered
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = [ ( "c1", "Port 8080" ) ]
                  , typing = Just "c1"
                  }
                , { name = "t keeps the text the box holds"
                  , before = neitherInBox
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = [ ( "c1", "Neither" ) ]
                  , typing = Just "c1"
                  }
                , { name = "the box taking the cursor keeps the text it holds"
                  , before = neitherInBox
                  , msg = Page.ThreadsMsg (Threads.FieldFocused "c1")
                  , want = [ ( "c1", "Neither" ) ]
                  , typing = Just "c1"
                  }
                , { name = "a tap on the typed answer keeps the text the box holds"
                  , before = neitherInBox
                  , msg = Page.ThreadsMsg (Threads.TypedAnswerPressed "c1")
                  , want = [ ( "c1", "Neither" ) ]
                  , typing = Just "c1"
                  }
                , { name = "the box taking the cursor leaves an emptied box empty"
                  , before = emptiedBox
                  , msg = Page.ThreadsMsg (Threads.FieldFocused "c1")
                  , want = [ ( "c1", "" ) ]
                  , typing = Just "c1"
                  }
                , { name = "t fills an emptied box again"
                  , before = emptiedBox
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = [ ( "c1", ledger ) ]
                  , typing = Just "c1"
                  }
                , { name = "a tap on the typed answer fills an emptied box again"
                  , before = emptiedBox
                  , msg = Page.ThreadsMsg (Threads.TypedAnswerPressed "c1")
                  , want = [ ( "c1", ledger ) ]
                  , typing = Just "c1"
                  }
                , { name = "after Enter on an emptied box, the box taking the cursor fills it again"
                  , before = apply [ Page.ThreadsMsg (Threads.TypedKeyed "c1"), Page.ThreadsMsg (Threads.TypingLeft "c1") ] emptiedBox
                  , msg = Page.ThreadsMsg (Threads.FieldFocused "c1")
                  , want = [ ( "c1", ledger ) ]
                  , typing = Just "c1"
                  }
                , { name = "t leaves a locked card's box empty, with the cursor not in it"
                  , before = ledgerLocked
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = []
                  , typing = Nothing
                  }
                , { name = "a tap on the typed answer leaves a locked card's box empty, with the cursor not in it"
                  , before = ledgerLocked
                  , msg = Page.ThreadsMsg (Threads.TypedAnswerPressed "c1")
                  , want = []
                  , typing = Nothing
                  }
                , { name = "t puts nothing in an open card's box"
                  , before = threeOpen
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = []
                  , typing = Just "c1"
                  }
                , { name = "t puts nothing in the box of a card answered with an option"
                  , before = withCards [ answered "c1" ]
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = []
                  , typing = Just "c1"
                  }
                , { name = "t puts nothing in a parked card's box"
                  , before = withCards [ later "c1" ]
                  , msg = Page.ThreadsMsg (Threads.TypeKeyed "c1")
                  , want = []
                  , typing = Just "c1"
                  }
                ]
            )
        , test "a tap on the typed answer of another card focuses it and takes the cursor" <|
            \_ ->
                apply [ Page.ThreadsMsg (Threads.CardFocused "c2"), Page.ThreadsMsg (Threads.TypedAnswerPressed "c1"), Page.ThreadsMsg (Threads.CardFocused "c1") ] ledgerAnswered
                    |> focusAndTyping
                    |> Expect.equal (Ok ( Just "c1", Just "c1" ))
        , test "Enter on the text t put back answers with it again and moves on" <|
            \_ ->
                clicked (apply [ Page.ThreadsMsg (Threads.TypeKeyed "c1") ] ledgerAnswered) (Page.ThreadsMsg (Threads.TypedKeyed "c1"))
                    |> Expect.equal { sent = [ Requests.answerRequest "page-1" "page-1:1" "c1" ledger ], focused = Just "c2", typing = Nothing, typed = "" }
        , test "leaving the box after an edit keeps the answer as it was, and the edited text in the box" <|
            \_ ->
                apply [ Page.ThreadsMsg (Threads.TypeKeyed "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" (ledger ++ " (or both)")), Page.ThreadsMsg (Threads.TypingLeft "c1") ] ledgerAnswered
                    |> Expect.all
                        [ viewing
                            >> Query.find [ id "card-c1" ]
                            >> Query.find [ class "typed-answer" ]
                            >> Query.has [ text (" " ++ ledger ++ " ✓") ]
                        , .threads >> .typed >> Expect.equal (Dict.fromList [ ( "c1", ledger ++ " (or both)" ) ])
                        ]
        , describe "TypingLeft"
            [ test "ends typing and keeps focus" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypingLeft "c1")) (typingIn "c1")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c1", Nothing ))
            , test "keeps the typed text" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypingLeft "c1")) (typedIn "c1" "Ledg")
                        |> typedOf "c1"
                        |> Expect.equal "Ledg"
            , test "makes no request" <|
                \_ ->
                    Main.requestsFor (typedIn "c1" "Ledg") (Page.ThreadsMsg (Threads.TypingLeft "c1"))
                        |> Expect.equal []
            ]
        , describe "TypedKeyed"
            [ test "focuses the next card in the stack" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c1")) (typedIn "c1" "Ledger")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c2", Nothing ))
            , test "keeps focus on the stack's last card" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c4")) (typedIn "c4" "Ledger")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c4", Nothing ))
            , test "moves focus past a card that is not shown" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c2")) (typedIn "c2" "Ledger")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c4", Nothing ))
            , test "moves focus to the next source's card" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c2")) (typedIn "c2" "Ledger" |> withBoardOf twoSources)
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c3", Nothing ))
            , test "moves nothing when the text is blank" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c1")) (typedIn "c1" "   ")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c1", Just "c1" ))
            , test "moves nothing when nothing was typed" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c1")) (typingIn "c1")
                        |> focusAndTyping
                        |> Expect.equal (Ok ( Just "c1", Just "c1" ))
            , test "clears the typed text" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedKeyed "c1")) (typedIn "c1" "Ledger")
                        |> typedOf "c1"
                        |> Expect.equal ""
            , test "makes the answer request for the typed text" <|
                \_ ->
                    Main.requestsFor (typedIn "c1" "Ledger") (Page.ThreadsMsg (Threads.TypedKeyed "c1"))
                        |> Expect.equal [ Requests.answerRequest (typedIn "c1" "Ledger").page "page-1:1" "c1" "Ledger" ]
            ]
        , describe "TypedUsed"
            [ test "clears the typed text" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.TypedUsed "c1")) (typedIn "c1" "Ledger")
                        |> typedOf "c1"
                        |> Expect.equal ""
            , test "makes the answer request for the typed text" <|
                \_ ->
                    Main.requestsFor (typedIn "c1" "Ledger") (Page.ThreadsMsg (Threads.TypedUsed "c1"))
                        |> Expect.equal [ Requests.answerRequest (typedIn "c1" "Ledger").page "page-1:1" "c1" "Ledger" ]
            ]
        , describe "l and h land on the first shown card of the next or previous stack"
            (List.map
                (\{ name, focus, key, want } ->
                    test name <|
                        \_ ->
                            press (focusedIn stacked focus) key
                                |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved want)))
                )
                [ { name = "l from the first card skips a sent card to the next stack's first shown card", focus = "c2", key = "l", want = "c4" }
                , { name = "l from a later card of a stack still lands on the next stack's first card", focus = "c5", key = "l", want = "c6" }
                , { name = "h from a later card of a stack lands on the previous stack's first card", focus = "c5", key = "h", want = "c2" }
                , { name = "h passes over a stack with no shown cards", focus = "c4", key = "h", want = "c2" }
                , { name = "l passes over a stack with no shown cards", focus = "c2", key = "l", want = "c4" }
                , { name = "h lands on an answered card", focus = "c6", key = "h", want = "c4" }
                , { name = "l on the last stack's first card stays on it", focus = "c6", key = "l", want = "c6" }
                , { name = "l on a later card of the last stack stays on it", focus = "c7", key = "l", want = "c7" }
                , { name = "h on the first stack's first shown card stays on it", focus = "c2", key = "h", want = "c2" }
                , { name = "a session with two sources is one stack: h from its second source's card goes to the stack before", focus = "c7", key = "h", want = "c4" }
                ]
            )
        , describe "l and h with a focused card that is not shown give the Start here card"
            (List.map
                (\{ name, model, key } ->
                    test name <|
                        \_ ->
                            press model key
                                |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c1")))
                )
                [ { name = "l from a sent card", model = focusedOn "c3", key = "l" }
                , { name = "h from a sent card", model = focusedOn "c3", key = "h" }
                , { name = "l from a card whose session is gone", model = focusedOn "gone", key = "l" }
                , { name = "h from a card whose session is gone", model = focusedOn "gone", key = "h" }
                ]
            )
        , describe "with nothing focused l and h give the Start here card"
            [ test "l" <|
                \_ ->
                    press (withCards [ answered "c1", open "c2" ]) "l"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c2")))
            , test "h" <|
                \_ ->
                    press (withCards [ answered "c1", open "c2" ]) "h"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c2")))
            ]
        , describe "l and h are ignored"
            (List.map
                (\{ name, event } ->
                    test name <|
                        \_ ->
                            decode (focusedIn stacked "c2") event
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ { name = "l in an input", event = keyEvent "l" "INPUT" False noMods }
                , { name = "h in a textarea", event = keyEvent "h" "TEXTAREA" False noMods }
                , { name = "l in a select", event = keyEvent "l" "SELECT" False noMods }
                , { name = "h in a content-editable element", event = keyEvent "h" "DIV" True noMods }
                , { name = "l with Ctrl held", event = keyEvent "l" "BODY" False { noMods | ctrl = True } }
                , { name = "h with Alt held", event = keyEvent "h" "BODY" False { noMods | alt = True } }
                , { name = "l with Meta held", event = keyEvent "l" "BODY" False { noMods | meta = True } }
                ]
            )
        , describe "a held key's repeats"
            (List.concatMap
                (\{ name, model, key, mods, want } ->
                    [ test (name ++ " gives its message on a first keydown") <|
                        \_ ->
                            decode model (repeatEvent key mods False)
                                |> Expect.equal (Ok want)
                    , test (name ++ " is ignored on a repeat") <|
                        \_ ->
                            decode model (repeatEvent key mods True)
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                    ]
                )
                [ { name = "an option letter", model = focusedIn optionDetailed "c1", key = "a", mods = noMods, want = Page.ThreadsMsg (Threads.OptionKeyed "c1" "o1") }
                , { name = "Shift and an option letter", model = focusedIn optionDetailed "c1", key = "C", mods = shifted, want = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "o3") }
                , { name = "p", model = focusedOn "c1", key = "p", mods = noMods, want = Page.ThreadsMsg (Threads.ParkKeyed "c1") }
                , { name = "Shift+D", model = focusedIn detailed "c1", key = "D", mods = shifted, want = Page.ThreadsMsg (Threads.DetailsKeyed "c1") }
                , { name = "u", model = focusedOn "c1", key = "u", mods = noMods, want = Page.ThreadsMsg Threads.UndoKeyed }
                , { name = "Shift+S", model = focusedOn "c1", key = "S", mods = shifted, want = Page.ThreadsMsg (Threads.SendKeyed "s1") }
                ]
            )
        , describe "a held move key keeps moving"
            (List.map
                (\{ name, focus, key, want } ->
                    test name <|
                        \_ ->
                            decode (focusedIn stacked focus) (repeatEvent key noMods True)
                                |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved want)))
                )
                [ { name = "j on a repeat moves to the next card", focus = "c4", key = "j", want = "c5" }
                , { name = "k on a repeat moves to the previous card", focus = "c5", key = "k", want = "c4" }
                , { name = "l on a repeat moves to the next stack", focus = "c2", key = "l", want = "c4" }
                , { name = "h on a repeat moves to the previous stack", focus = "c5", key = "h", want = "c2" }
                ]
            )
        , describe "CardMoved"
            [ test "focuses the card and ends typing like CardFocused" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.CardMoved "c2")) (typingIn "c1")
                        |> Page.encodeModel
                        |> Decode.decodeValue
                            (Decode.map2 Tuple.pair
                                (Decode.field "focused" (Decode.nullable Decode.string))
                                (Decode.field "typing" (Decode.nullable Decode.string))
                            )
                        |> Expect.equal (Ok ( Just "c2", Nothing ))
            , test "makes no request" <|
                \_ ->
                    Main.requestsFor (focusedOn "c1") (Page.ThreadsMsg (Threads.CardMoved "c2"))
                        |> Expect.equal []
            ]
        , describe "key rules no browser test runs"
            [ test "b on a focused answered card picks its second option again" <|
                \_ ->
                    press answeredWithNine "b"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.OptionKeyed "c1" "o2")))
            , test "a re-pick by letter makes the answer request" <|
                \_ ->
                    Main.requestsFor answeredWithNine (Page.ThreadsMsg (Threads.OptionKeyed "c1" "o2"))
                        |> Expect.equal [ Requests.answerRequest answeredWithNine.page "page-1:1" "c1" "o2" ]
            , test "CardMoved leaves an open option details box on the card focus left" <|
                \_ ->
                    update (Page.ThreadsMsg (Threads.CardMoved "c2")) (optionShown "c1" "o3" (focusedIn optionDetailed "c1"))
                        |> .threads
                        |> .optionDetails
                        |> Expect.equal (Dict.fromList [ ( "c1", "o3" ) ])
            , test "with the key list open, j still moves to the next card" <|
                \_ ->
                    press (keyListOpen (focusedOn "c1")) "j"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c2")))
            , test "with the key list open, b still picks the second option" <|
                \_ ->
                    press (keyListOpen (focusedOn "c1")) "b"
                        |> Expect.equal (Ok (Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090")))
            , test "Enter on a blank typed answer makes no request" <|
                \_ ->
                    Main.requestsFor (typedIn "c1" "   ") (Page.ThreadsMsg (Threads.TypedKeyed "c1"))
                        |> Expect.equal []
            , describe "l walks a project's stacks before the next project's"
                (List.map
                    (\{ name, focus, want } ->
                        test name <|
                            \_ ->
                                press (focusedIn sharedProject focus) "l"
                                    |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved want)))
                    )
                    [ { name = "l goes to the same project's next stack, past a session posted in between", focus = "c1", want = "c3" }
                    , { name = "l from a project's last stack goes to the next project", focus = "c3", want = "c2" }
                    ]
                )
            , describe "l and j walk what arrived while the page was open in the order shown"
                [ test "l from the shown lane's last card goes to the lane that arrived, though the board lists that lane first" <|
                    \_ ->
                        let
                            shop : Snapshot.Session
                            shop =
                                { emptySession | project = "/work/shop", cards = [ open "c1", open "c2" ] }

                            cafe : Snapshot.Session
                            cafe =
                                { emptySession | session = "s4", project = "/work/cafe", cards = [ open "c3", open "c4" ] }

                            arrived : Page.Model
                            arrived =
                                arrivedAfter [ shop ] [ cafe, shop ]
                        in
                        press (focusedIn arrived "c2") "l"
                            |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c3")))
                , test "j and k go through a topic's cards one after another, though the board lists another card between them" <|
                    \_ ->
                        let
                            shown : Page.Model
                            shown =
                                withCards
                                    [ { card | id = "c1", source = "dk-mt7.3", topic = "dk-mt7" }
                                    , { card | id = "c2", source = "dk-47j.1" }
                                    , { card | id = "c3", source = "dk-mt7.4", topic = "dk-mt7" }
                                    ]
                        in
                        ( press (focusedIn shown "c1") "j", press (focusedIn shown "c2") "k" )
                            |> Expect.equal
                                ( Ok (Page.ThreadsMsg (Threads.CardMoved "c3")), Ok (Page.ThreadsMsg (Threads.CardMoved "c3")) )
                , test "j and k go to a follow-up right under its thread, though the board lists another card between them" <|
                    \_ ->
                        let
                            shown : Page.Model
                            shown =
                                withCards
                                    [ open "c1"
                                    , open "c2"
                                    , { card | id = "c3", follows = Just { card = "c1", question = "Which port?", answer = "" } }
                                    ]
                        in
                        ( press (focusedIn shown "c1") "j", press (focusedIn shown "c2") "k" )
                            |> Expect.equal
                                ( Ok (Page.ThreadsMsg (Threads.CardMoved "c3")), Ok (Page.ThreadsMsg (Threads.CardMoved "c3")) )
                , test "j from the last shown card goes to a card of an earlier source drawn below it, though the board lists it higher" <|
                    \_ ->
                        let
                            build : Snapshot.Card
                            build =
                                { card | id = "c1", source = "build" }

                            deploy : Snapshot.Card
                            deploy =
                                { card | id = "c2", source = "deploy" }

                            laterBuild : Snapshot.Card
                            laterBuild =
                                { card | id = "c3", source = "build" }

                            arrived : Page.Model
                            arrived =
                                arrivedAfter
                                    [ { emptySession | project = "/work/shop", cards = [ build, deploy ] } ]
                                    [ { emptySession | project = "/work/shop", cards = [ build, laterBuild, deploy ] } ]
                        in
                        press (focusedIn arrived "c2") "j"
                            |> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved "c3")))
                ]
            ]
        ]


sharedProject : Page.Model
sharedProject =
    withSessions
        [ { emptySession | project = "/work/shop", cards = [ open "c1" ] }
        , { emptySession | session = "s2", project = "/work/till", cards = [ open "c2" ] }
        , { emptySession | session = "s3", project = "/work/shop", cards = [ open "c3" ] }
        ]


keyListOpen : Page.Model -> Page.Model
keyListOpen model =
    update (Page.KeyListMsg KeyList.KeyListToggled) model


answeredWithNine : Page.Model
answeredWithNine =
    focusedIn (withCards [ { card | options = nineOptions, status = Answered, answer = "o1" } ]) "c1"


type alias Mods =
    { ctrl : Bool, alt : Bool, meta : Bool, shift : Bool }


noMods : Mods
noMods =
    { ctrl = False, alt = False, meta = False, shift = False }


press : Page.Model -> String -> Result Decode.Error Page.Msg
press model k =
    decode model (keyEvent k "BODY" False noMods)


pressShifted : Page.Model -> String -> Result Decode.Error Page.Msg
pressShifted model k =
    decode model (keyEvent k "BODY" False { noMods | shift = True })


decode : Page.Model -> Encode.Value -> Result Decode.Error Page.Msg
decode model event =
    Decode.decodeValue (PageKeys.cardKeyDecoder model) event


repeatEvent : String -> Mods -> Bool -> Encode.Value
repeatEvent k mods isRepeat =
    Encode.object
        [ ( "key", Encode.string k )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "repeat", Encode.bool isRepeat )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string "BODY" )
                , ( "isContentEditable", Encode.bool False )
                ]
          )
        ]


keyEvent : String -> String -> Bool -> Mods -> Encode.Value
keyEvent k tagName editable mods =
    Encode.object
        [ ( "key", Encode.string k )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string tagName )
                , ( "isContentEditable", Encode.bool editable )
                ]
          )
        ]


openAndScrolls : ( Page.Model, Cmd Page.Msg ) -> ( Set.Set ( String, String ), Bool )
openAndScrolls ( model, cmd ) =
    ( model.threads.open, cmd /= Cmd.none )


optionDetailsAndScrolls : ( Page.Model, Cmd Page.Msg ) -> ( Dict.Dict String String, Bool )
optionDetailsAndScrolls ( model, cmd ) =
    ( model.threads.optionDetails, cmd /= Cmd.none )


ledger : String
ledger =
    "Ledger\nor Journal"


ledgerAnswered : Page.Model
ledgerAnswered =
    withCards [ { card | id = "c1", status = Answered, answer = ledger }, open "c2" ]


neitherInBox : Page.Model
neitherInBox =
    apply [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" "Neither"), Page.ThreadsMsg (Threads.TypingLeft "c1") ] ledgerAnswered


emptiedBox : Page.Model
emptiedBox =
    apply [ Page.ThreadsMsg (Threads.TypeKeyed "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" ""), Page.ThreadsMsg (Threads.TypingLeft "c1") ] ledgerAnswered


ledgerLocked : Page.Model
ledgerLocked =
    apply [ Page.ThreadsMsg (Threads.SendPressed "s1"), Page.ThreadsMsg (Threads.CardFocused "c1") ] ledgerAnswered


focusedOn : String -> Page.Model
focusedOn cardId =
    update (Page.ThreadsMsg (Threads.CardFocused cardId)) boarded


typingIn : String -> Page.Model
typingIn cardId =
    update (Page.ThreadsMsg (Threads.FieldFocused cardId)) boarded


typingWithBeadAndReport : String -> Page.Model
typingWithBeadAndReport cardId =
    apply [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), Page.ReporterMsg Reporter.ReportOpened ] (typingIn cardId)


boarded : Page.Model
boarded =
    withSessions
        [ { emptySession | session = "s1", cards = [ open "c1", later "c2", sent "c3", answered "c4" ] }
        , { emptySession | session = "s2", project = "/work/q", cards = [ { card | id = "c5", source = "post-7" } ] }
        ]


stacked : Page.Model
stacked =
    withSessions
        [ { emptySession | cards = [ sent "c1", later "c2" ] }
        , { emptySession | session = "s2", project = "/work/q", cards = [ sent "c3" ] }
        , { emptySession | session = "s3", project = "/work/r", cards = [ answered "c4", later "c5" ] }
        , { emptySession
            | session = "s4"
            , project = "/work/s"
            , cards = [ { card | id = "c6", source = "story-1" }, { card | id = "c7", source = "story-2" } ]
          }
        ]


twoSources : Page.Model
twoSources =
    withCards [ open "c1", open "c2", { card | id = "c3", source = "story-2" } ]


shifted : Mods
shifted =
    { noMods | shift = True }


answeredInTwoSessions : Page.Model
answeredInTwoSessions =
    withSessions
        [ { emptySession | session = "s1", cards = [ open "c1", answered "c2" ] }
        , { emptySession | session = "s2", project = "/work/q", cards = [ answered "c3" ] }
        ]


answeredTwoSources : Page.Model
answeredTwoSources =
    withCards [ answered "c1", { card | id = "c2", source = "story-2" } ]


focusedIn : Page.Model -> String -> Page.Model
focusedIn model cardId =
    update (Page.ThreadsMsg (Threads.CardFocused cardId)) model


threeOpen : Page.Model
threeOpen =
    withCards [ open "c1", open "c2", open "c3" ]


typedOnThreeOpen : String -> String -> Page.Model
typedOnThreeOpen cardId text =
    update (Page.ThreadsMsg (Threads.FieldFocused cardId)) threeOpen
        |> update (Page.ThreadsMsg (Threads.TypedChanged cardId text))


clicked : Page.Model -> Page.Msg -> { sent : List Requests.Request, focused : Maybe String, typing : Maybe String, typed : String }
clicked before msg =
    let
        after : Page.Model
        after =
            update msg before
    in
    { sent = Main.requestsFor before msg
    , focused = TestPage.focusedThread after
    , typing = after.threads.typing
    , typed = Dict.values after.threads.typed |> String.concat
    }


movedBy : Page.Model -> Page.Msg -> { focused : Maybe String, scrollPending : Bool, typing : Maybe String, typed : Dict.Dict String String }
movedBy before msg =
    let
        after : Page.Model
        after =
            update msg before
    in
    { focused = TestPage.focusedThread after
    , scrollPending = after.threads.scrollPending
    , typing = after.threads.typing
    , typed = after.threads.typed
    }


{-| The page with a snapshot whose last change was on this card.
-}
undoable : String -> Page.Model -> Page.Model
undoable cardId model =
    let
        board : Snapshot.Snapshot
        board =
            model.board
    in
    { model | board = { board | undo = Just cardId } }


withCards : List Snapshot.Card -> Page.Model
withCards cards =
    withSessions [ { emptySession | session = "s1", cards = cards } ]


withSessions : List Snapshot.Session -> Page.Model
withSessions sessions =
    update (TestPage.boardLoaded { emptyBoard | sessions = sessions }) TestPage.fresh


arrivedAfter : List Snapshot.Session -> List Snapshot.Session -> Page.Model
arrivedAfter first later_ =
    update (TestPage.boardLoaded { emptyBoard | seq = 2, sessions = later_ }) (withSessions first)


{-| The fixtures' card with no briefing, which would be a stop of its own.
-}
card : Snapshot.Card
card =
    let
        briefed : Snapshot.Card
        briefed =
            Fixtures.card
    in
    { briefed | briefing = "", briefingDoc = [] }


open : String -> Snapshot.Card
open cardId =
    { card | id = cardId }


later : String -> Snapshot.Card
later cardId =
    { card | id = cardId, status = Later }


sent : String -> Snapshot.Card
sent cardId =
    { card | id = cardId, status = Sent, answer = "8080" }


answered : String -> Snapshot.Card
answered cardId =
    { card | id = cardId, status = Answered, answer = "8080" }


nineOptions : List String
nineOptions =
    [ "o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8", "o9" ]


withOptions : List String -> String -> Snapshot.Card
withOptions options cardId =
    { card | id = cardId, options = options }


focusedCard : Page.Model -> Result Decode.Error (Maybe String)
focusedCard model =
    Page.encodeModel model
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))


focusAndTyping : Page.Model -> Result Decode.Error ( Maybe String, Maybe String )
focusAndTyping model =
    Page.encodeModel model
        |> Decode.decodeValue
            (Decode.map2 Tuple.pair
                (Decode.field "focused" (Decode.nullable Decode.string))
                (Decode.field "typing" (Decode.nullable Decode.string))
            )


typedIn : String -> String -> Page.Model
typedIn cardId text =
    update (Page.ThreadsMsg (Threads.TypedChanged cardId text)) (typingIn cardId)


typedOf : String -> Page.Model -> String
typedOf cardId model =
    Dict.get cardId model.threads.typed |> Maybe.withDefault ""


withBoardOf : Page.Model -> Page.Model -> Page.Model
withBoardOf source model =
    { model | board = source.board, threads = (\threads -> { threads | order = source.threads.order }) model.threads }


twoDetails : String -> Snapshot.Card
twoDetails cardId =
    { card | id = cardId, details = [ { emptyDetail | title = "Today" }, { emptyDetail | title = "Later", body = "We will use 8080.", bodyDoc = RichText.fromText "We will use 8080." } ] }


sameTitled : Page.Model
sameTitled =
    withCards [ { card | details = (oneDetail card).details ++ (oneDetail card).details } ]


{-| An element by the page positions of its top and bottom edges.
-}
spanning : ( Float, Float ) -> { y : Float, height : Float }
spanning ( top, bottom ) =
    { y = top, height = bottom - top }


oneDetail : Snapshot.Card -> Snapshot.Card
oneDetail c =
    { c | details = [ { emptyDetail | title = "Today" } ] }


detailed : Page.Model
detailed =
    withSessions
        [ { emptySession
            | cards = [ twoDetails "c1", oneDetail (later "c2"), oneDetail (sent "c3"), oneDetail (answered "c4"), open "c5" ]
          }
        ]


detailedTwoSources : Page.Model
detailedTwoSources =
    withCards [ open "c1", open "c2", oneDetail { card | id = "c3", source = "story-2" } ]


opened : List ( String, String ) -> Page.Model -> Page.Model
opened pairs model =
    { model | threads = (\threads -> { threads | open = Set.union (Set.fromList pairs) threads.open }) model.threads }


optionDetailedCard : String -> Snapshot.Card
optionDetailedCard cardId =
    { card
        | id = cardId
        , options = nineOptions
        , details =
            [ { emptyDetail | title = "Why o3", body = "Nothing else listens there.", bodyDoc = RichText.fromText "Nothing else listens there.", option = Just "o3" }
            , { emptyDetail | title = "Why o1", body = "The default.", bodyDoc = RichText.fromText "The default.", option = Just "o1" }
            , { emptyDetail | title = "Plain", body = "Not tied to an option.", bodyDoc = RichText.fromText "Not tied to an option.", option = Nothing }
            ]
    }


optionDetailed : Page.Model
optionDetailed =
    withSessions
        [ { emptySession
            | session = "s1"
            , cards =
                [ optionDetailedCard "c1"
                , asOptionDetailed (later "c2")
                , sent "c3"
                , asOptionDetailed (answered "c4")
                , { card
                    | id = "c5"
                    , options = [ "o1", "o2" ]
                    , details = [ { emptyDetail | title = "Why o3", body = "Not an option.", bodyDoc = RichText.fromText "Not an option.", option = Just "o3" } ]
                  }
                , withOptions nineOptions "c6"
                ]
          }
        ]


optionDetailedTwoSources : Page.Model
optionDetailedTwoSources =
    withCards [ open "c1", open "c2", asOptionDetailed { card | id = "c3", source = "story-2" } ]


optionShown : String -> String -> Page.Model -> Page.Model
optionShown cardId option model =
    { model | threads = (\threads -> { threads | optionDetails = Dict.insert cardId option threads.optionDetails }) model.threads }


asOptionDetailed : Snapshot.Card -> Snapshot.Card
asOptionDetailed c =
    { c | options = nineOptions, details = (optionDetailedCard c.id).details }
