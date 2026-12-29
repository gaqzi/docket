module State.Changes.Refusals exposing (Refusals, RefusedRename, boardShown, decoder, empty, encode, endRefusal, forgetLog, fromStorage, hold, placeRefusals, refusedRemoves, refusedRenames, refusedSlots, showRefusal, storedSlots, storedSlotsId, unknownEntry, why, withoutHeld, withoutKeys)

{-| Why docket refused the owner's changes: where each refusal shows, which
snapshots end it, and how they are saved. A refused message is not here: the
queue keeps it in its place among the messages. Every function here is pure.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import State.Changes.Change as Change exposing (Action(..), Change)
import State.Snapshot as Snapshot exposing (Snapshot)


{-| A rename docket refused: the name the owner typed, the one the page showed
before and the project of the Work line, with docket's reason.
-}
type alias RefusedRename =
    { session : String
    , typed : String
    , old : String
    , project : String
    , why : String
    }


{-| A refused remove as it is saved, at the seq of the snapshot the page held
then.
-}
type alias RefusedRemove =
    { name : String
    , project : String
    , why : String
    , seq : Int
    , onWork : Bool
    }


{-| A refused stored change and docket's reason, waiting for a snapshot to say
where it shows.
-}
type alias HeldRefusal =
    { change : Change
    , why : String
    }


{-| One refusal. It holds no more than is saved of it: a Remove has its action,
with no cards, and the seq of the snapshot shown then; a Rename its action;
another of today's kinds neither. A later kind at any place, and any kind at a
later place, has its card, its action, with no push keys, and the seq.
-}
type alias Refusal =
    { place : Change.RefusedOn
    , why : String
    , seq : Int
    , card : String
    , action : Maybe Action
    }


{-| `entries` holds the refusals by the text of their place, and held those of
stored changes not yet placed, oldest first.
-}
type Refusals
    = Refusals
        { entries : Dict String Refusal
        , held : List HeldRefusal
        }


empty : Refusals
empty =
    Refusals { entries = Dict.empty, held = [] }


{-| Why the last change refused at this place was refused, if it was.
-}
why : Change.RefusedOn -> Refusals -> Maybe String
why place (Refusals refusals) =
    Dict.get (Change.placeText place).text refusals.entries
        |> Maybe.map .why


{-| The refused renames, in the order of their sessions' ids.
-}
refusedRenames : Refusals -> List RefusedRename
refusedRenames (Refusals refusals) =
    Dict.values refusals.entries
        |> List.filterMap
            (\entry ->
                case entry.action of
                    Just (Rename renamed) ->
                        Just { session = renamed.session, typed = renamed.name, old = renamed.old, project = renamed.project, why = entry.why }

                    _ ->
                        Nothing
            )


{-| The refused removes, in the order of their sessions' ids.
-}
refusedRemoves : Refusals -> List { session : String, name : String, project : String, onWork : Bool, why : String }
refusedRemoves (Refusals refusals) =
    Dict.values refusals.entries
        |> List.filterMap
            (\entry ->
                case entry.action of
                    Just (Remove removed) ->
                        Just { session = removed.session, name = removed.name, project = removed.project, onWork = removed.onWork, why = entry.why }

                    _ ->
                        Nothing
            )


{-| The number of slots docket refused last, with its reason, if it did.
-}
refusedSlots : Refusals -> Maybe { slots : Int, why : String }
refusedSlots (Refusals refusals) =
    Dict.get (Change.placeText Change.OnSlots).text refusals.entries
        |> Maybe.andThen
            (\entry ->
                case entry.action of
                    Just (SetSlots set) ->
                        Just { slots = set.slots, why = entry.why }

                    _ ->
                        Nothing
            )


{-| Docket's reason for refusing to mark read an entry it does not hold.
-}
unknownEntry : String -> String
unknownEntry entry =
    "unknown entry " ++ entry


{-| Forgets why the last change refused at this place was refused; a removed
stack's line stands for every id on its Work line.
-}
endRefusal : List Snapshot.Running -> Change.RefusedOn -> Refusals -> Refusals
endRefusal running place (Refusals refusals) =
    let
        left : Dict String Refusal
        left =
            Dict.remove (Change.placeText place).text refusals.entries
    in
    Refusals
        { refusals
            | entries =
                case place of
                    Change.OnRemove session ->
                        let
                            otherLine : String -> Refusal -> Bool
                            otherLine _ entry =
                                case entry.place of
                                    Change.OnRemove id ->
                                        Snapshot.lineId running id /= Snapshot.lineId running session

                                    _ ->
                                        True
                        in
                        Dict.filter otherLine left

                    _ ->
                        left
        }


{-| Keeps the refusal of a stored change until a snapshot says where it shows.
-}
hold : String -> Change -> Refusals -> Refusals
hold reason change (Refusals refusals) =
    Refusals { refusals | held = refusals.held ++ [ { change = change, why = reason } ] }


{-| Drops the refusals not yet placed.
-}
withoutHeld : Refusals -> Refusals
withoutHeld (Refusals refusals) =
    Refusals { refusals | held = [] }


{-| Keeps why the change was refused, at its place: a Send's or a Close's only
while the snapshot holds that stack, a Rename's not when a newer change
replaces it, as `replaced` says, and a SetSlots' neither then nor once it is
followed.
-}
showRefusal : Snapshot -> (Action -> Bool) -> String -> Change -> Refusals -> Refusals
showRefusal board replaced reason refused refusals =
    case Change.refusedOn refused.card refused.action of
        Just place ->
            let
                kept : Bool
                kept =
                    case refused.action of
                        Send send ->
                            List.member send.session (stacksOn board)

                        Close session ->
                            List.member session (closeRefusalSessions board)

                        Rename _ ->
                            not (replaced refused.action)

                        SetSlots set ->
                            not (set.followed || replaced refused.action)

                        _ ->
                            True
            in
            if kept then
                put (entryOf board place reason refused) refusals

            else
                refusals

        Nothing ->
            refusals


entryOf : Snapshot -> Change.RefusedOn -> String -> Change -> Refusal
entryOf board place reason refused =
    let
        bare : Refusal
        bare =
            { place = place, why = reason, seq = 0, card = "", action = Nothing }

        whole : Refusal
        whole =
            { bare | seq = board.seq, card = refused.card, action = Just (Change.withoutKeys refused).action }
    in
    -- no saved field takes a later place, so only a whole refusal is saved there
    if fieldOf place == Nothing then
        whole

    else
        case refused.action of
            Remove removed ->
                { bare | seq = board.seq, action = Just (Remove { removed | cards = [] }) }

            Rename _ ->
                { bare | action = Just refused.action }

            Pick _ ->
                bare

            Typed _ ->
                bare

            Park ->
                bare

            TakeBack _ ->
                bare

            Send _ ->
                bare

            Notify _ ->
                bare

            SwitchScheduler _ ->
                bare

            Close _ ->
                bare

            Dismiss _ ->
                bare

            ReadEntry _ ->
                bare

            -- a later kind; a Message has no place and does not get here
            _ ->
                whole


put : Refusal -> Refusals -> Refusals
put entry (Refusals refusals) =
    Refusals { refusals | entries = Dict.insert (Change.placeText entry.place).text entry refusals.entries }


{-| Places the held refusals on this snapshot: one whose card or stack it shows
is kept there. Returns the refusals and the reasons of the others, oldest first.
-}
placeRefusals : (Action -> Bool) -> Snapshot -> Refusals -> ( Refusals, List String )
placeRefusals replaced board (Refusals refusals) =
    let
        ( shown, gone ) =
            List.partition (.change >> isOnBoard board) refusals.held
    in
    ( List.foldl (\h -> showRefusal board replaced h.why h.change) (Refusals { refusals | held = [] }) shown
    , List.map .why gone
    )


isOnBoard : Snapshot -> Change -> Bool
isOnBoard board c =
    case Change.refusedOn c.card c.action of
        Just place ->
            stands board board.seq place

        Nothing ->
            False


{-| Whether this snapshot lets a refusal stand, one kept at this seq.
-}
stands : Snapshot -> Int -> Change.RefusedOn -> Bool
stands board =
    let
        cards : List String
        cards =
            liveCardIds board

        stacks : List String
        stacks =
            stacksOn board

        refusable : List String
        refusable =
            closeRefusalSessions board

        holdsStack : String -> Bool
        holdsStack session =
            List.member session stacks || List.member (Snapshot.lineId board.running session) stacks
    in
    \seq place ->
        case Change.endsOn place of
            Change.UnlessCardHeld card ->
                List.member card cards

            Change.UnlessStackHeld session ->
                List.member session stacks

            Change.UnlessStackOrStartedHeld session ->
                List.member session refusable

            Change.OnceStackHeldLater session ->
                not (board.seq > seq && holdsStack session)

            Change.UnlessMessagesHeld session ->
                List.any (\s -> s.session == session && not (List.isEmpty s.messages)) board.sessions

            Change.UnlessEntryHeld entry ->
                List.any (\e -> e.id == entry) board.feed

            Change.OnlyByNewOne ->
                True


{-| Forgets the refusals that this snapshot ends.
-}
boardShown : Snapshot -> Refusals -> Refusals
boardShown board (Refusals refusals) =
    let
        standsOn : Int -> Change.RefusedOn -> Bool
        standsOn =
            stands board
    in
    Refusals { refusals | entries = Dict.filter (\_ entry -> standsOn entry.seq entry.place) refusals.entries }


{-| Forgets the refusals that a whole snapshot from another log says nothing of.
-}
forgetLog : Refusals -> Refusals
forgetLog (Refusals refusals) =
    let
        outlasts : String -> Refusal -> Bool
        outlasts _ entry =
            case Change.endsOn entry.place of
                Change.OnceStackHeldLater _ ->
                    False

                Change.UnlessMessagesHeld _ ->
                    False

                _ ->
                    True
    in
    Refusals { refusals | entries = Dict.filter outlasts refusals.entries }


{-| The sessions whose stack the snapshot holds: those with a thread.
-}
stacksOn : Snapshot -> List String
stacksOn board =
    board.sessions
        |> List.filter Snapshot.hasThreads
        |> List.map .session


{-| The sessions for which the page keeps why a close was refused: those of
stacksOn, and those docket started, whose Work line shows it without a card.
-}
closeRefusalSessions : Snapshot -> List String
closeRefusalSessions board =
    stacksOn board
        ++ (board.sessions |> List.filter (\s -> s.firstPrompt /= Nothing) |> List.map .session)


liveCardIds : Snapshot -> List String
liveCardIds board =
    List.concatMap Snapshot.liveCards board.sessions |> List.map .id


{-| The refusals with the keys of every held Notify's device blank, for a
report.
-}
withoutKeys : Refusals -> Refusals
withoutKeys (Refusals refusals) =
    Refusals { refusals | held = List.map (\held -> { held | change = Change.withoutKeys held.change }) refusals.held }



-- Saving


{-| The id under which storage keeps the refused number of slots. It is no
change's, and an item with it is no change, so it is never sent.
-}
storedSlotsId : String
storedSlotsId =
    "refused:slots"


{-| The refused number of slots as an item of the page's storage, which, unlike
the other refusals, outlasts a reload; Nothing when none is refused.
-}
storedSlots : Refusals -> Maybe Encode.Value
storedSlots (Refusals refusals) =
    Dict.get (Change.placeText Change.OnSlots).text refusals.entries
        |> Maybe.andThen
            (\entry ->
                Maybe.map
                    (\action -> Encode.object (( "id", Encode.string storedSlotsId ) :: otherFields entry action))
                    entry.action
            )


{-| The refusals that the items of the page's storage hold.
-}
fromStorage : List Decode.Value -> Refusals
fromStorage items =
    let
        stored : Decoder (Maybe Refusal)
        stored =
            Decode.field "id" Decode.string
                |> Decode.andThen
                    (\id ->
                        if id == storedSlotsId then
                            otherDecoder

                        else
                            Decode.succeed Nothing
                    )
    in
    items
        |> List.filterMap (Decode.decodeValue stored >> Result.toMaybe >> Maybe.andThen identity)
        |> List.foldl put empty


{-| The nine saved fields an old page reads and writes, each with the place its
refusals have, by the id they are saved under.
-}
savedPlaces : Dict String (String -> Change.RefusedOn)
savedPlaces =
    Dict.fromList
        [ ( "refusals", Change.OnCard )
        , ( "sendRefusals", Change.OnSend )
        , ( "closeRefusals", Change.OnClose )
        , ( "removeRefusals", Change.OnRemove )
        , ( "notifyRefusal", always Change.OnNotifications )
        , ( "switchRefusal", always Change.OnScheduler )
        , ( "dismissRefusals", Change.OnDismiss )
        , ( "renameRefusals", Change.OnRename )
        , ( "feedRefusals", Change.OnEntry )
        ]


{-| The saved field of this place; Nothing for a later place.
-}
fieldOf : Change.RefusedOn -> Maybe String
fieldOf place =
    Dict.toList savedPlaces
        |> List.filter (\( _, at ) -> at (Change.placeText place).id == place)
        |> List.head
        |> Maybe.map Tuple.first


{-| Which of the nine saved fields keeps the refusal; Nothing for one of a later
kind, whatever its place, or at a later place: it is saved in otherRefusals. Of
today's kinds at today's places only a Remove and a Rename keep their action.
-}
fieldFor : Refusal -> Maybe String
fieldFor entry =
    case entry.action of
        Nothing ->
            fieldOf entry.place

        Just (Remove _) ->
            fieldOf entry.place

        Just (Rename _) ->
            fieldOf entry.place

        Just _ ->
            Nothing


{-| The fields of a saved queue that keep refusals.
-}
encode : Refusals -> List ( String, Encode.Value )
encode (Refusals refusals) =
    let
        savedIn : String -> List ( String, Refusal )
        savedIn field =
            Dict.values refusals.entries
                |> List.filter (\entry -> fieldFor entry == Just field)
                |> List.map (\entry -> ( (Change.placeText entry.place).id, entry ))

        reasons : String -> List ( String, Encode.Value )
        reasons field =
            List.map (Tuple.mapSecond (.why >> Encode.string)) (savedIn field)

        alone : String -> List ( String, Encode.Value )
        alone field =
            List.map (\( _, entry ) -> ( field, Encode.string entry.why )) (savedIn field)

        filled : String -> List ( String, Encode.Value ) -> List ( String, Encode.Value )
        filled field values =
            if List.isEmpty values then
                []

            else
                [ ( field, Encode.object values ) ]

        removes : List ( String, Encode.Value )
        removes =
            savedIn "removeRefusals"
                |> List.filterMap
                    (\( session, entry ) ->
                        case entry.action of
                            Just (Remove removed) ->
                                Just ( session, encodeRefusedRemove { name = removed.name, project = removed.project, why = entry.why, seq = entry.seq, onWork = removed.onWork } )

                            _ ->
                                Nothing
                    )

        renames : List ( String, Encode.Value )
        renames =
            savedIn "renameRefusals"
                |> List.filterMap
                    (\( session, entry ) ->
                        case entry.action of
                            Just (Rename renamed) ->
                                Just ( session, encodeRefusedRename { session = renamed.session, typed = renamed.name, old = renamed.old, project = renamed.project, why = entry.why } )

                            _ ->
                                Nothing
                    )

        others : List ( String, Encode.Value )
        others =
            Dict.toList refusals.entries
                |> List.filter (\( _, entry ) -> fieldFor entry == Nothing)
                |> List.filterMap
                    (\( key, entry ) ->
                        Maybe.map (\action -> ( key, encodeOther entry action )) entry.action
                    )
    in
    [ ( "refusals", Encode.object (reasons "refusals") )
    , ( "sendRefusals", Encode.object (reasons "sendRefusals") )
    ]
        ++ (if List.isEmpty refusals.held then
                []

            else
                [ ( "held", Encode.list encodeHeld refusals.held ) ]
           )
        ++ alone "notifyRefusal"
        ++ alone "switchRefusal"
        ++ filled "closeRefusals" (reasons "closeRefusals")
        ++ filled "removeRefusals" removes
        ++ filled "dismissRefusals" (reasons "dismissRefusals")
        ++ filled "renameRefusals" renames
        ++ filled "feedRefusals" (reasons "feedRefusals")
        ++ filled "otherRefusals" others


encodeRefusedRename : RefusedRename -> Encode.Value
encodeRefusedRename refused =
    Encode.object
        [ ( "session", Encode.string refused.session )
        , ( "typed", Encode.string refused.typed )
        , ( "old", Encode.string refused.old )
        , ( "project", Encode.string refused.project )
        , ( "why", Encode.string refused.why )
        ]


refusedRenameDecoder : Decoder RefusedRename
refusedRenameDecoder =
    Decode.map5 RefusedRename
        (Decode.field "session" Decode.string)
        (Decode.field "typed" Decode.string)
        (Decode.field "old" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "why" Decode.string)


encodeRefusedRemove : RefusedRemove -> Encode.Value
encodeRefusedRemove refused =
    Encode.object
        [ ( "name", Encode.string refused.name )
        , ( "project", Encode.string refused.project )
        , ( "why", Encode.string refused.why )
        , ( "seq", Encode.int refused.seq )
        , ( "onWork", Encode.bool refused.onWork )
        ]


refusedRemoveDecoder : Decoder RefusedRemove
refusedRemoveDecoder =
    Decode.map5 RefusedRemove
        -- "" on a queue saved before names
        (Decode.oneOf [ Decode.field "name" Decode.string, Decode.succeed "" ])
        (Decode.field "project" Decode.string)
        (Decode.field "why" Decode.string)
        (Decode.field "seq" Decode.int)
        Change.onWorkDecoder


encodeHeld : HeldRefusal -> Encode.Value
encodeHeld held =
    Encode.object [ ( "change", Change.encodeChange held.change ), ( "why", Encode.string held.why ) ]


heldDecoder : Decoder HeldRefusal
heldDecoder =
    Decode.map2 HeldRefusal
        (Decode.field "change" Change.changeDecoder)
        (Decode.field "why" Decode.string)


encodeOther : Refusal -> Action -> Encode.Value
encodeOther entry action =
    Encode.object (otherFields entry action)


otherFields : Refusal -> Action -> List ( String, Encode.Value )
otherFields entry action =
    [ ( "card", Encode.string entry.card )
    , ( "action", Change.encodeAction action )
    , ( "why", Encode.string entry.why )
    , ( "seq", Encode.int entry.seq )
    ]


{-| Nothing for an action that has no place.
-}
otherDecoder : Decoder (Maybe Refusal)
otherDecoder =
    Decode.map4
        (\card action reason seq ->
            Change.refusedOn card action
                |> Maybe.map (\place -> { place = place, why = reason, seq = seq, card = card, action = Just action })
        )
        (Decode.field "card" Decode.string)
        (Decode.field "action" Change.actionDecoder)
        (Decode.field "why" Decode.string)
        (Decode.field "seq" Decode.int)


{-| Reads back what encode wrote into a saved queue, also before it wrote any
field but refusals.
-}
decoder : Decoder Refusals
decoder =
    let
        optional : Decoder (List a) -> Decoder (List a)
        optional read =
            Decode.oneOf [ read, Decode.succeed [] ]

        byId : String -> Decoder value -> (Change.RefusedOn -> String -> value -> Refusal) -> Decoder (List Refusal)
        byId field value entry =
            Decode.field field (Decode.dict value)
                |> Decode.map
                    (\saved ->
                        Dict.toList saved
                            |> List.filterMap (\( id, read ) -> Maybe.map (\at -> entry (at id) id read) (Dict.get field savedPlaces))
                    )

        bare : Change.RefusedOn -> String -> Refusal
        bare place reason =
            { place = place, why = reason, seq = 0, card = "", action = Nothing }

        reasons : String -> Decoder (List Refusal)
        reasons field =
            byId field Decode.string (\place _ reason -> bare place reason)

        alone : String -> Decoder (List Refusal)
        alone field =
            Decode.field field Decode.string
                |> Decode.map
                    (\reason ->
                        Dict.get field savedPlaces
                            |> Maybe.map (\at -> [ bare (at "") reason ])
                            |> Maybe.withDefault []
                    )

        removes : Decoder (List Refusal)
        removes =
            byId "removeRefusals"
                refusedRemoveDecoder
                (\place session r ->
                    { place = place, why = r.why, seq = r.seq, card = "", action = Just (Remove { session = session, name = r.name, project = r.project, cards = [], onWork = r.onWork }) }
                )

        renames : Decoder (List Refusal)
        renames =
            byId "renameRefusals"
                refusedRenameDecoder
                (\place _ r ->
                    { place = place, why = r.why, seq = 0, card = "", action = Just (Rename { session = r.session, name = r.typed, old = r.old, project = r.project }) }
                )

        others : Decoder (List Refusal)
        others =
            Decode.field "otherRefusals" (Decode.dict otherDecoder)
                |> Decode.map (Dict.values >> List.filterMap identity)

        entries : Decoder (List Refusal)
        entries =
            [ optional (reasons "sendRefusals")
            , optional (reasons "closeRefusals")
            , optional removes
            , optional (alone "notifyRefusal")
            , optional (alone "switchRefusal")
            , optional (reasons "dismissRefusals")
            , optional renames
            , optional (reasons "feedRefusals")
            , optional others
            ]
                |> List.foldl (Decode.map2 (++)) (reasons "refusals")
    in
    Decode.map2 (\read held -> List.foldl put (Refusals { entries = Dict.empty, held = held }) read)
        entries
        (optional (Decode.field "held" (Decode.list heldDecoder)))
