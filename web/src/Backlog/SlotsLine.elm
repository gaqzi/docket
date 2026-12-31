module Backlog.SlotsLine exposing (words)

{-| The line under the scheduler's switch: how many slots are taken and, while
one is free and the scheduler is on, what docket's last pass found to keep it
empty. The page writes the words from the counts.
-}

import State.Snapshot as Snapshot


{-| The line of the slots, with `on` as the switch shows; none for a snapshot
saved before docket counted the slots taken.
-}
words : { on : Bool } -> Snapshot.Slots -> Maybe String
words switch slots =
    Maybe.map
        (\taken ->
            let
                reasons : List String
                reasons =
                    if switch.on && taken < slots.number then
                        slots.held |> Maybe.map why |> Maybe.withDefault []

                    else
                        []
            in
            String.join " " ((String.fromInt taken ++ " of " ++ String.fromInt slots.number ++ " slots taken.") :: reasons)
        )
        slots.taken


{-| The sentences of what keeps a free slot empty.
-}
why : Snapshot.Held -> List String
why held =
    case held of
        Snapshot.Stopped failed ->
            [ "Docket could not look for work: " ++ failed ]

        Snapshot.Counted found ->
            let
                unreadable : List String
                unreadable =
                    if List.isEmpty found.unreadable then
                        []

                    else
                        [ "The beads of " ++ listed found.unreadable ++ " could not be read." ]

                sentences : List String
                sentences =
                    countsSentence found
                        ++ startableSentence found.startable
                        ++ refusedSentence (not (List.isEmpty unreadable)) found.refused
                        ++ unreadable
            in
            if List.isEmpty sentences then
                [ "Nothing else can start." ]

            else
                sentences


countsSentence : Snapshot.Counts -> List String
countsSentence found =
    let
        parts : List String
        parts =
            List.filterMap identity
                [ counted found.waiting "waits for another bead" "wait for another bead"
                , counted found.startedBefore "was started before" "were started before"
                , counted found.workedOn "is being worked on" "are being worked on"
                , counted found.onHold "is on hold" "are on hold"
                , counted found.inUnmarkedEpic "is in an epic that is not marked ready" "are in an epic that is not marked ready"
                , counted found.noMarkedSubEpic "is an epic with no marked sub-epic" "are epics with no marked sub-epic"
                , counted found.storyBesideSubEpics "is a story beside sub-epics" "are stories beside sub-epics"
                , counted found.emptyEpic "is an epic with nothing open in it" "are epics with nothing open in them"
                ]
    in
    if List.isEmpty parts then
        []

    else
        [ "Of the beads marked ready, " ++ listed parts ++ "." ]


counted : Int -> String -> String -> Maybe String
counted count one more =
    if count == 0 then
        Nothing

    else if count == 1 then
        Just ("1 " ++ one)

    else
        Just (String.fromInt count ++ " " ++ more)


startableSentence : Int -> List String
startableSentence count =
    counted count "more is ready and starts when docket looks next." "more are ready and start when docket looks next."
        |> Maybe.map List.singleton
        |> Maybe.withDefault []


{-| The refused start, whose reason is rex's own text: it gets a full stop only
when a sentence follows and it ends with none.
-}
refusedSentence : Bool -> Maybe Snapshot.Refusal -> List String
refusedSentence followed refused =
    case refused of
        Nothing ->
            []

        Just start ->
            let
                sentence : String
                sentence =
                    start.id ++ " could not be started: " ++ start.why
            in
            if followed && not (List.any (\end -> String.endsWith end sentence) [ ".", "!", "?" ]) then
                [ sentence ++ "." ]

            else
                [ sentence ]


{-| "a", "a and b" or "a, b and c".
-}
listed : List String -> String
listed items =
    case List.reverse items of
        last :: second :: rest ->
            String.join ", " (List.reverse (second :: rest)) ++ " and " ++ last

        _ ->
            String.concat items
