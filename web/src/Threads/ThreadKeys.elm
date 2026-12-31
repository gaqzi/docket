module Threads.ThreadKeys exposing (shownCardKeyDecoder)

{-| Which message a key gives on the threads: the keys of the card the owner is
on, and those that move from it. What the messages do is Threads.elm's.
-}

import Json.Decode as Decode exposing (Decoder)
import Kit.Keys as Keys
import Threads.ShownThreads exposing (Stop(..), shownCard, stacks, startStop, stopAfter, threadOf)
import Threads.Threads as Threads


{-| The decoder for the keys of the threads.
-}
shownCardKeyDecoder : Threads.Context -> Threads.State -> Decoder Threads.Msg
shownCardKeyDecoder context state =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (\key -> firstOf [ Keys.lookup Keys.Card key, Keys.lookup Keys.Page key ]) of
                    Just action ->
                        actionKeyed (Threads.shown context state ()) action

                    Nothing ->
                        Decode.fail "not a card key"
            )


firstOf : List (Maybe a) -> Maybe a
firstOf options =
    List.filterMap identity options |> List.head


{-| The decoder of a key's action; fails for the actions that keyDecoder takes.
-}
actionKeyed : Threads.Shown pressed -> Keys.Action -> Decoder Threads.Msg
actionKeyed threads action =
    case action of
        Keys.NextCard ->
            cardMove threads 1

        Keys.PreviousCard ->
            cardMove threads -1

        Keys.NextStack ->
            stackMove threads 1

        Keys.PreviousStack ->
            stackMove threads -1

        Keys.Park ->
            parkKeyed threads

        Keys.GoBack ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.UndoKeyed)

        Keys.TypeAnswer ->
            typeKeyed threads

        Keys.Send ->
            sendKeyed threads

        Keys.Leave ->
            typingLeft threads

        Keys.Details ->
            detailsKeyed threads

        Keys.OptionDetails index ->
            optionDetailsKeyed threads index

        Keys.PickOption index ->
            optionKeyed threads index

        Keys.StartSession ->
            Decode.fail "keyDecoder takes this key"

        Keys.OpenReport ->
            Decode.fail "keyDecoder takes this key"

        Keys.ToggleKeyList ->
            Decode.fail "keyDecoder takes this key"

        Keys.Close ->
            Decode.fail "keyDecoder takes this key"

        Keys.Use ->
            Decode.fail "the answer field takes this key"

        Keys.NextBead ->
            Decode.fail "beadKeyDecoder takes this key"

        Keys.PreviousBead ->
            Decode.fail "beadKeyDecoder takes this key"

        Keys.Priority ->
            Decode.fail "beadKeyDecoder takes this key"


{-| The thread the owner is on, for the keys that act on a thread.
-}
focusedThread : Threads.Shown pressed -> Maybe String
focusedThread threads =
    Maybe.andThen threadOf threads.focused


{-| The message that moves the owner to a stop.
-}
movedTo : Stop -> Threads.Msg
movedTo stop =
    case stop of
        ThreadStop card ->
            Threads.CardMoved card

        BriefingStop briefing ->
            Threads.BriefingMoved briefing


{-| Starts typing in the focused card's field; fails when nothing is focused.
-}
typeKeyed : Threads.Shown pressed -> Decoder Threads.Msg
typeKeyed threads =
    case focusedThread threads of
        Just focused ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.TypeKeyed focused)

        Nothing ->
            Decode.fail "no card is focused"


{-| Leaves the field being typed in, unless Ctrl, Alt or Meta is held; fails
when no field is being typed in.
-}
typingLeft : Threads.Shown pressed -> Decoder Threads.Msg
typingLeft threads =
    case threads.typing of
        Just card ->
            Keys.noModifiers |> Decode.map (\() -> Threads.TypingLeft card)

        Nothing ->
            Decode.fail "no field is being typed in"


{-| Puts the focused card off; fails when nothing is focused.
-}
parkKeyed : Threads.Shown pressed -> Decoder Threads.Msg
parkKeyed threads =
    case focusedThread threads of
        Just focused ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.ParkKeyed focused)

        Nothing ->
            Decode.fail "no card is focused"


{-| Sends the stack of the stop the owner is on; fails when they are on none or
it has nothing to send.
-}
sendKeyed : Threads.Shown pressed -> Decoder Threads.Msg
sendKeyed threads =
    case threads.focused |> Maybe.andThen (Threads.sendableSessionOf threads) of
        Just session ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.SendKeyed session)

        Nothing ->
            Decode.fail "no stack with answers to send holds where the owner is"


{-| Opens or closes the focused card's details; fails when nothing is focused
or the card has no details.
-}
detailsKeyed : Threads.Shown pressed -> Decoder Threads.Msg
detailsKeyed threads =
    case focusedThread threads |> Maybe.andThen (\id -> Maybe.map (Tuple.pair id) (shownCard threads id)) of
        Just ( focused, card ) ->
            if List.isEmpty card.details then
                Decode.fail "the card has no details"

            else
                Keys.keyedOnce |> Decode.map (\() -> Threads.DetailsKeyed focused)

        Nothing ->
            Decode.fail "no card with details is focused"


{-| Shows the details of the focused card's option at the index; fails when the
card is not shown, has no such option or no detail names it.
-}
optionDetailsKeyed : Threads.Shown pressed -> Int -> Decoder Threads.Msg
optionDetailsKeyed threads index =
    case focusedThread threads |> Maybe.andThen (\id -> Maybe.map (Tuple.pair id) (shownCard threads id)) of
        Just ( focused, card ) ->
            case List.head (List.drop index card.options) of
                Just option ->
                    if List.any (\d -> d.option == Just option) card.details then
                        Keys.keyedOnce |> Decode.map (\() -> Threads.OptionDetailsKeyed focused option)

                    else
                        Decode.fail "no detail is for that option"

                Nothing ->
                    Decode.fail "no such option"

        Nothing ->
            Decode.fail "no card is focused"


{-| Picks the focused card's option at the index.
-}
optionKeyed : Threads.Shown pressed -> Int -> Decoder Threads.Msg
optionKeyed threads index =
    case focusedThread threads of
        Just focused ->
            case List.head (List.drop index (optionsOf threads focused)) of
                Just option ->
                    Keys.keyedOnce |> Decode.map (\() -> Threads.OptionKeyed focused option)

                Nothing ->
                    Decode.fail "no such option"

        Nothing ->
            Decode.fail "no card is focused"


{-| The options of a shown card; none when the card is not shown.
-}
optionsOf : Threads.Shown pressed -> String -> List String
optionsOf threads id =
    shownCard threads id
        |> Maybe.map .options
        |> Maybe.withDefault []


cardMove : Threads.Shown pressed -> Int -> Decoder Threads.Msg
cardMove threads offset =
    Keys.keyedOutsideFields
        |> Decode.andThen
            (\() ->
                case stopAfter threads offset of
                    Just stop ->
                        Decode.succeed (movedTo stop)

                    Nothing ->
                        Decode.fail "no card to move to"
            )


{-| The first stop of the stack `offset` places from the focused one's stack;
the focused stop itself when that is past the first or last stack; where the
owner starts when nothing shown is focused.
-}
stackMove : Threads.Shown pressed -> Int -> Decoder Threads.Msg
stackMove threads offset =
    Keys.keyedOutsideFields
        |> Decode.andThen
            (\() ->
                let
                    all : List (List Stop)
                    all =
                        stacks threads

                    target : Maybe Stop
                    target =
                        threads.focused
                            |> Maybe.andThen
                                (\focused ->
                                    all
                                        |> List.indexedMap Tuple.pair
                                        |> List.filter (Tuple.second >> List.member focused)
                                        |> List.head
                                        |> Maybe.map Tuple.first
                                )
                            |> Maybe.andThen
                                (\i ->
                                    if i + offset < 0 || i + offset >= List.length all then
                                        threads.focused

                                    else
                                        List.drop (i + offset) all |> List.head |> Maybe.andThen List.head
                                )
                            |> orElse (startStop threads)
                in
                case target of
                    Just stop ->
                        Decode.succeed (movedTo stop)

                    Nothing ->
                        Decode.fail "no card to move to"
            )


orElse : Maybe a -> Maybe a -> Maybe a
orElse fallback first =
    case first of
        Just _ ->
            first

        Nothing ->
            fallback
