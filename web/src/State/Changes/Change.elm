module State.Changes.Change exposing (About, Action(..), Change, Draft, Ends(..), RefusedOn(..), Reply(..), Shown, Undo(..), about, actionDecoder, changeDecoder, draft, dropsMessagesOf, encodeAction, encodeChange, endsOn, isMessage, newChange, onWorkDecoder, placeText, refusedOn, removedCards, sentCards, withoutCard, withoutKeys)

{-| The kinds of change the owner makes on the page: what each does, in one
description of each, and how one is stored. Every function here is pure.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import State.Snapshot as Snapshot exposing (Status(..))
import State.Snapshot.Push as Push


{-| How an attempt at a change ended: taken at a log seq (0 when docket named
none), refused with docket's reason, or not known to have arrived.
-}
type Reply
    = Landed Int
    | Refused String
    | Failed


{-| What a change does. TakeBack names the change of this page it undoes, when
it is one. Send sends a session's answers, those on the named cards. Notify
turns notifications on or off for the browser's subscription. SwitchScheduler
turns the scheduler on or off. SetSlots sets how many runs of the scheduler may
be unfinished at once; followed says that a later change event of the field sent
nothing, so that a refusal of it is not kept. Close closes the tab of the named session. Remove
takes a session, with its cards of that time, off the page; name is what the page called it then. Message sends a session the
owner's text; name and project are those the page showed it under. Dismiss drops
a session's messages not picked up. Rename gives a session the owner's name; old
and project are the name and the Work line's project the page showed it under,
the project "" for a stack. ReadEntry marks the feed's entry of that id read.
-}
type Action
    = Pick String
    | Typed String
    | Park
    | TakeBack (Maybe String)
    | Send { session : String, cards : List String }
    | Notify { on : Bool, device : Push.Subscription }
    | SwitchScheduler { on : Bool }
    | SetSlots { slots : Int, followed : Bool }
    | Close String
    | Remove { session : String, name : String, project : String, cards : List String, onWork : Bool }
    | Message { session : String, name : String, project : String, text : String }
    | Dismiss { session : String }
    | Rename { session : String, name : String, old : String, project : String }
    | ReadEntry String


{-| What a card shows of its state.
-}
type alias Shown =
    { status : Status
    , answer : String
    }


{-| One change to one card: what the card showed before it and shows with it.
A Send, a Notify, a SwitchScheduler, a SetSlots, a Close, a Remove, a Message, a Dismiss,
a Rename or a ReadEntry names no card here, and shows nothing of its own.
-}
type alias Change =
    { id : String
    , card : String
    , action : Action
    , before : Shown
    , shows : Shown
    }


{-| What the owner asks for, before the queue gives it an id: the card it is on,
what it does and what that card shows.
-}
type alias Draft =
    { card : String
    , action : Action
    , shown : Shown
    }


{-| The draft of a change of a kind that is on no card.
-}
draft : Action -> Draft
draft action =
    { card = "", action = action, shown = { status = Open, answer = "" } }


{-| What the queue asks of a kind of change. shows is what its card shows with
it, Nothing for what the card showed. past says whether undo may go back to what
it showed, answers whether it gives its card an answer. takes holds the cards it
takes, what they then show, and whether one with no card left is dropped when a
change ahead of it is refused. unshownAtItsSeq says that a snapshot at the very
seq it landed at does not show it yet, outlastsWholeBoard that it still counts
after a whole snapshot, once that one already asked is not asked again, and
refusalWaits that the refusal of a stored one waits for a snapshot.
-}
type alias About =
    { shows : Maybe Shown
    , past : Bool
    , answers : Bool
    , undo : Undo
    , takes : Maybe { cards : List String, shownAs : Status, goneWhenEmpty : Bool }
    , unshownAtItsSeq : Bool
    , outlastsWholeBoard : Bool
    , once : Bool
    , refusalWaits : Bool
    }


{-| What undo does with a change: it is removed while idle and otherwise taken
back on its card, or removed only while no attempt was made and never taken
back, or left alone.
-}
type Undo
    = TakenBack
    | RemovedUntilTried
    | NotUndone


about : Action -> About
about action =
    case action of
        Pick answer ->
            answering answer

        Typed answer ->
            answering answer

        Park ->
            { shows = Just { status = Later, answer = "" }
            , past = True
            , answers = False
            , undo = TakenBack
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False
            , refusalWaits = True
            }

        TakeBack _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = TakenBack
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False
            , refusalWaits = True
            }

        Send send ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = RemovedUntilTried
            , takes = Just { cards = send.cards, shownAs = Sent, goneWhenEmpty = True }
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False
            , refusalWaits = True
            }

        Notify _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False
            , refusalWaits = True
            }

        SwitchScheduler _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False
            , refusalWaits = True
            }

        SetSlots _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False

            -- a refused number stands in its field without the snapshot
            , refusalWaits = False
            }

        Close _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = True
            , refusalWaits = True
            }

        Remove removed ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone

            -- a Remove of a session with no live card is still sent
            , takes = Just { cards = removed.cards, shownAs = Withdrawn, goneWhenEmpty = False }
            , unshownAtItsSeq = True

            -- a removed stack's line waits for a snapshot past its seq
            , outlastsWholeBoard = True
            , once = False

            -- a removed stack's line stands without the snapshot
            , refusalWaits = False
            }

        Message _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False

            -- a session's messages stand without the snapshot
            , refusalWaits = False
            }

        Dismiss _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False
            , outlastsWholeBoard = False
            , once = False

            -- a session's messages stand without the snapshot
            , refusalWaits = False
            }

        Rename _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False

            -- a new name waits for a snapshot at its seq
            , outlastsWholeBoard = True
            , once = False

            -- a refused rename's line stands without the snapshot
            , refusalWaits = False
            }

        ReadEntry _ ->
            { shows = Nothing
            , past = False
            , answers = False
            , undo = NotUndone
            , takes = Nothing
            , unshownAtItsSeq = False

            -- a read entry waits for a snapshot at its seq
            , outlastsWholeBoard = True
            , once = False

            -- a feed entry's refusal is kept by its id
            , refusalWaits = False
            }


{-| About a pick or a typed answer.
-}
answering : String -> About
answering answer =
    { shows = Just { status = Answered, answer = answer }
    , past = True
    , answers = True
    , undo = TakenBack
    , takes = Nothing
    , unshownAtItsSeq = False
    , outlastsWholeBoard = False
    , once = False
    , refusalWaits = True
    }


{-| The place a refusal shows on: a card, the stack or line of a session by what
was refused there, a feed entry, or the page's one for notifications, the
scheduler or its number of slots.
-}
type RefusedOn
    = OnCard String
    | OnSend String
    | OnClose String
    | OnRemove String
    | OnDismiss String
    | OnRename String
    | OnEntry String
    | OnNotifications
    | OnScheduler
    | OnSlots


{-| Where a refusal of the action on this card shows; Nothing for a Message,
whose refusals are all kept.
-}
refusedOn : String -> Action -> Maybe RefusedOn
refusedOn card action =
    case action of
        Pick _ ->
            Just (OnCard card)

        Typed _ ->
            Just (OnCard card)

        Park ->
            Just (OnCard card)

        TakeBack _ ->
            Just (OnCard card)

        Send send ->
            Just (OnSend send.session)

        Notify _ ->
            Just OnNotifications

        SwitchScheduler _ ->
            Just OnScheduler

        SetSlots _ ->
            Just OnSlots

        Close session ->
            Just (OnClose session)

        Remove removed ->
            Just (OnRemove removed.session)

        Message _ ->
            Nothing

        Dismiss dismissed ->
            Just (OnDismiss dismissed.session)

        Rename renamed ->
            Just (OnRename renamed.session)

        ReadEntry entry ->
            Just (OnEntry entry)


{-| A place as text, which keys its refusal in the page's memory and, for a
place with no saved field of its own, in storage; and the id it names, "" when
it names none.
-}
placeText : RefusedOn -> { text : String, id : String }
placeText place =
    let
        at : String -> String -> { text : String, id : String }
        at kind id =
            { text = kind ++ ":" ++ id, id = id }
    in
    case place of
        OnCard card ->
            at "card" card

        OnSend session ->
            at "send" session

        OnClose session ->
            at "close" session

        OnRemove session ->
            at "remove" session

        OnDismiss session ->
            at "dismiss" session

        OnRename session ->
            at "rename" session

        OnEntry entry ->
            at "entry" entry

        OnNotifications ->
            at "notifications" ""

        OnScheduler ->
            at "scheduler" ""

        OnSlots ->
            at "slots" ""


{-| Which snapshots end a refusal. A new change at its place ends any of them.
OnceStackHeldLater and UnlessMessagesHeld also end on a snapshot from another
log.
-}
type Ends
    = UnlessCardHeld String
    | UnlessStackHeld String
    | UnlessStackOrStartedHeld String
    | OnceStackHeldLater String
    | UnlessMessagesHeld String
    | UnlessEntryHeld String
    | OnlyByNewOne


endsOn : RefusedOn -> Ends
endsOn place =
    case place of
        OnCard card ->
            UnlessCardHeld card

        OnSend session ->
            UnlessStackHeld session

        OnClose session ->
            UnlessStackOrStartedHeld session

        OnRemove session ->
            OnceStackHeldLater session

        OnDismiss session ->
            UnlessMessagesHeld session

        OnRename _ ->
            OnlyByNewOne

        OnEntry entry ->
            UnlessEntryHeld entry

        OnNotifications ->
            OnlyByNewOne

        OnScheduler ->
            OnlyByNewOne

        OnSlots ->
            OnlyByNewOne


{-| Whether docket drops the session's messages on taking the change.
-}
dropsMessagesOf : String -> Change -> Bool
dropsMessagesOf session c =
    case c.action of
        Dismiss dismissed ->
            dismissed.session == session

        Remove removed ->
            removed.session == session

        _ ->
            False


isMessage : Change -> Bool
isMessage c =
    case c.action of
        Message _ ->
            True

        _ ->
            False


{-| The cards a Remove takes; none for any other change.
-}
removedCards : Change -> List String
removedCards c =
    case c.action of
        Remove removed ->
            removed.cards

        _ ->
            []


{-| The cards a Send takes; none for any other change.
-}
sentCards : Change -> List String
sentCards c =
    case c.action of
        Send send ->
            send.cards

        _ ->
            []


{-| A Send that no longer takes the card; any other change as it is.
-}
withoutCard : String -> Change -> Change
withoutCard card c =
    case c.action of
        Send send ->
            { c | action = Send { send | cards = List.filter ((/=) card) send.cards } }

        _ ->
            c


newChange : String -> String -> Action -> { before : Shown, shows : Shown } -> Int -> ( Int, Change )
newChange page card action states made =
    ( made + 1
    , { id = page ++ ":" ++ String.fromInt (made + 1)
      , card = card
      , action = action
      , before = states.before
      , shows = states.shows
      }
    )


{-| The change with the keys of a Notify's device blank.
-}
withoutKeys : Change -> Change
withoutKeys c =
    case c.action of
        Notify notify ->
            { c | action = Notify { notify | device = Push.withoutKeys notify.device } }

        _ ->
            c


{-| False for a remove stored before it said where it was pressed.
-}
onWorkDecoder : Decoder Bool
onWorkDecoder =
    Decode.oneOf [ Decode.field "onWork" Decode.bool, Decode.succeed False ]


encodeChange : Change -> Encode.Value
encodeChange c =
    Encode.object
        [ ( "id", Encode.string c.id )
        , ( "card", Encode.string c.card )
        , ( "action", encodeAction c.action )
        , ( "before", encodeShown c.before )
        , ( "shows", encodeShown c.shows )
        ]


encodeAction : Action -> Encode.Value
encodeAction action =
    Encode.object
        (case action of
            Pick answer ->
                [ ( "type", Encode.string "pick" ), ( "answer", Encode.string answer ) ]

            Typed answer ->
                [ ( "type", Encode.string "typed" ), ( "answer", Encode.string answer ) ]

            Park ->
                [ ( "type", Encode.string "park" ) ]

            TakeBack target ->
                ( "type", Encode.string "takeBack" )
                    :: (target |> Maybe.map (\id -> [ ( "of", Encode.string id ) ]) |> Maybe.withDefault [])

            Send send ->
                [ ( "type", Encode.string "send" ), ( "session", Encode.string send.session ), ( "cards", Encode.list Encode.string send.cards ) ]

            Notify notify ->
                [ ( "type", Encode.string "notify" ), ( "on", Encode.bool notify.on ), ( "device", Push.encodeSubscription notify.device ) ]

            SwitchScheduler switch ->
                [ ( "type", Encode.string "switchScheduler" ), ( "on", Encode.bool switch.on ) ]

            SetSlots set ->
                ( "type", Encode.string "setSlots" )
                    :: ( "slots", Encode.int set.slots )
                    :: (if set.followed then
                            [ ( "followed", Encode.bool True ) ]

                        else
                            []
                       )

            Close session ->
                [ ( "type", Encode.string "close" ), ( "session", Encode.string session ) ]

            Remove removed ->
                [ ( "type", Encode.string "remove" ), ( "session", Encode.string removed.session ), ( "name", Encode.string removed.name ), ( "project", Encode.string removed.project ), ( "cards", Encode.list Encode.string removed.cards ), ( "onWork", Encode.bool removed.onWork ) ]

            Message message ->
                [ ( "type", Encode.string "message" ), ( "session", Encode.string message.session ), ( "name", Encode.string message.name ), ( "project", Encode.string message.project ), ( "text", Encode.string message.text ) ]

            Dismiss dismissed ->
                [ ( "type", Encode.string "dismiss" ), ( "session", Encode.string dismissed.session ) ]

            Rename renamed ->
                [ ( "type", Encode.string "rename" ), ( "session", Encode.string renamed.session ), ( "name", Encode.string renamed.name ), ( "old", Encode.string renamed.old ), ( "project", Encode.string renamed.project ) ]

            ReadEntry entry ->
                [ ( "type", Encode.string "readEntry" ), ( "entry", Encode.string entry ) ]
        )


encodeShown : Shown -> Encode.Value
encodeShown shown =
    Encode.object [ ( "status", Snapshot.encodeStatus shown.status ), ( "answer", Encode.string shown.answer ) ]


changeDecoder : Decoder Change
changeDecoder =
    Decode.map5 Change
        (Decode.field "id" Decode.string)
        (Decode.field "card" Decode.string)
        (Decode.field "action" actionDecoder)
        (Decode.field "before" shownDecoder)
        (Decode.field "shows" shownDecoder)


actionDecoder : Decoder Action
actionDecoder =
    Decode.field "type" Decode.string
        |> Decode.andThen
            (\name ->
                case name of
                    "pick" ->
                        Decode.map Pick (Decode.field "answer" Decode.string)

                    "typed" ->
                        Decode.map Typed (Decode.field "answer" Decode.string)

                    "park" ->
                        Decode.succeed Park

                    "takeBack" ->
                        Decode.map TakeBack (Decode.maybe (Decode.field "of" Decode.string))

                    "send" ->
                        Decode.map2 (\session cards -> Send { session = session, cards = cards })
                            (Decode.field "session" Decode.string)
                            (Decode.field "cards" (Decode.list Decode.string))

                    "notify" ->
                        Decode.map2 (\on device -> Notify { on = on, device = device })
                            (Decode.field "on" Decode.bool)
                            (Decode.field "device" Push.subscriptionDecoder)

                    "switchScheduler" ->
                        Decode.map (\on -> SwitchScheduler { on = on }) (Decode.field "on" Decode.bool)

                    "setSlots" ->
                        Decode.map2 (\slots followed -> SetSlots { slots = slots, followed = followed })
                            (Decode.field "slots" Decode.int)
                            (Decode.oneOf [ Decode.field "followed" Decode.bool, Decode.succeed False ])

                    "close" ->
                        Decode.map Close (Decode.field "session" Decode.string)

                    "remove" ->
                        Decode.map5 (\session heading project cards onWork -> Remove { session = session, name = heading, project = project, cards = cards, onWork = onWork })
                            (Decode.field "session" Decode.string)
                            -- a change stored before names calls the session by its id
                            (Decode.oneOf [ Decode.field "name" Decode.string, Decode.field "session" Decode.string ])
                            (Decode.field "project" Decode.string)
                            (Decode.field "cards" (Decode.list Decode.string))
                            onWorkDecoder

                    "message" ->
                        Decode.map4 (\session heading project text -> Message { session = session, name = heading, project = project, text = text })
                            (Decode.field "session" Decode.string)
                            (Decode.field "name" Decode.string)
                            (Decode.field "project" Decode.string)
                            (Decode.field "text" Decode.string)

                    "dismiss" ->
                        Decode.map (\session -> Dismiss { session = session })
                            (Decode.field "session" Decode.string)

                    "rename" ->
                        Decode.map4 (\session called old project -> Rename { session = session, name = called, old = old, project = project })
                            (Decode.field "session" Decode.string)
                            (Decode.field "name" Decode.string)
                            (Decode.field "old" Decode.string)
                            (Decode.field "project" Decode.string)

                    "readEntry" ->
                        Decode.map ReadEntry (Decode.field "entry" Decode.string)

                    _ ->
                        Decode.fail ("unknown change action " ++ name)
            )


shownDecoder : Decoder Shown
shownDecoder =
    Decode.map2 Shown
        (Decode.field "status" Snapshot.statusDecoder)
        (Decode.field "answer" Decode.string)
