module Threads.ShownThreads exposing (StackPlace(..), TopicPlace(..), answerOf, cardAfter, groupKeyOf, hasStack, placeOf, shownCard, shownCardsInOrder, shownLanes, shownSources, stacks, startHere, topicPlaces, typedIn)

{-| Which threads the page shows and in which order, and where the owner's
attention is among their cards. Every function here is pure.
-}

import Dict exposing (Dict)
import Kit.Keys as Keys
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.ShownSnapshot exposing (drawnCard, stackRemovals)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Card, Session, Snapshot, Status(..))
import Threads.CardView as CardView
import Threads.PageOrder exposing (PageOrder)


{-| What a project holds at a session's place: its stack, or the line of its
removal.
-}
type StackPlace
    = Stacked Session (List ( Card, List Card ))
    | Gone RemovedSessions.RemovedSession


{-| The card with the id, when it is shown.
-}
shownCard : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> String -> Maybe Snapshot.Card
shownCard model id =
    shownCardsInOrder model
        |> List.filter (\c -> c.id == id)
        |> List.head


{-| The shown card ids of each stack, in page order.
-}
stacks : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List (List String)
stacks model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.map (Tuple.second >> List.concatMap (Tuple.second >> List.map .id))


{-| The card `offset` places from the focused one in its stack, clamped to the
stack's ends; the Start here card when nothing is focused.
-}
cardAfter : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe String } -> Int -> Maybe String
cardAfter model offset =
    case model.focused of
        Nothing ->
            startHere model

        Just focused ->
            stacks model
                |> List.filter (List.member focused)
                |> List.head
                |> Maybe.map (Keys.neighbour focused offset)
                |> Maybe.withDefault (startHere model)


typedIn : { page | typed : Dict String String } -> String -> String
typedIn model card =
    Maybe.withDefault "" (Dict.get card model.typed)


{-| The projects the page draws, in the order the page keeps: each with what
stands at its sessions' places.
-}
shownLanes : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List ( String, List ( String, StackPlace ) )
shownLanes model =
    let
        removals : List RemovedSessions.RemovedSession
        removals =
            stackRemovals model

        entry : String -> ( String, List ( String, List String ) ) -> Maybe ( String, StackPlace )
        entry project (( id, _ ) as stack) =
            case List.filter (\r -> r.session == id) removals of
                removal :: _ ->
                    if removal.project == project then
                        Just ( id, Gone removal )

                    else
                        Nothing

                [] ->
                    shownStack model project stack
                        |> Maybe.map (\( s, shown ) -> ( id, Stacked s shown ))
    in
    model.order
        |> List.map (\( project, lane ) -> ( project, List.filterMap (entry project) lane ))
        |> List.filter (not << List.isEmpty << Tuple.second)


{-| The projects with a stack the page draws: each with its sessions and their
source groups, a group led by its first card.
-}
shownProjects : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List ( String, List ( Session, List ( Card, List Card ) ) )
shownProjects model =
    let
        stacked : ( String, StackPlace ) -> Maybe ( Session, List ( Card, List Card ) )
        stacked ( _, entry ) =
            case entry of
                Stacked s shown ->
                    Just ( s, shown )

                Gone _ ->
                    Nothing
    in
    shownLanes model
        |> List.map (\( project, entries ) -> ( project, List.filterMap stacked entries ))
        |> List.filter (not << List.isEmpty << Tuple.second)


{-| A stack with the cards the page draws; Nothing when the snapshot no longer
holds its session.
-}
shownStack : { page | board : Snapshot } -> String -> ( String, List ( String, List String ) ) -> Maybe ( Session, List ( Card, List Card ) )
shownStack model project ( id, groups ) =
    model.board.sessions
        |> List.filter (\s -> s.session == id && s.project == project)
        |> List.head
        |> Maybe.map (\s -> ( s, List.filterMap (shownGroup s) groups ))


shownGroup : Session -> ( String, List String ) -> Maybe ( Card, List Card )
shownGroup session ( _, ids ) =
    case
        ids
            |> List.filterMap (\id -> List.head (List.filter (\c -> c.id == id) session.cards))
    of
        first :: rest ->
            Just ( first, first :: rest )

        [] ->
            Nothing


{-| Where a source group stands: under no topic, first under the heading of its
topic, or further down under the same heading.
-}
type TopicPlace
    = NoTopic
    | FirstOfTopic String
    | WithinTopic


{-| Each source group of a stack with its place. A topic has one heading over the
groups that stand one after another, and none when its only source there has its
name.
-}
topicPlaces : List ( Card, List Card ) -> List ( TopicPlace, ( Card, List Card ) )
topicPlaces groups =
    let
        placed : List ( Card, List Card ) -> List ( TopicPlace, ( Card, List Card ) )
        placed run =
            case run of
                (( first, _ ) as group) :: rest ->
                    if first.topic == "" || List.all (\( c, _ ) -> c.source == c.topic) run then
                        List.map (Tuple.pair NoTopic) run

                    else
                        ( FirstOfTopic first.topic, group ) :: List.map (Tuple.pair WithinTopic) rest

                [] ->
                    []
    in
    List.concatMap placed (List.foldr joinTopic [] groups)


{-| The group at the head of the runs of one topic: in the first run when that
is of its topic, and otherwise in a run of its own.
-}
joinTopic : ( Card, List Card ) -> List (List ( Card, List Card )) -> List (List ( Card, List Card ))
joinTopic (( first, _ ) as group) runs =
    case runs of
        ((( next, _ ) :: _) as run) :: later ->
            if next.topic == first.topic then
                (group :: run) :: later

            else
                [ group ] :: runs

        _ ->
            [ group ] :: runs


{-| Each topic heading and source the page draws, with its project, in page order.
-}
shownSources : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List ( String, String )
shownSources model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.concatMap (\( session, groups ) -> List.map (\name -> ( name, session.project )) (List.concatMap namesOf (topicPlaces groups)))


{-| The topic heading over the group, when it has one, and its source.
-}
namesOf : ( TopicPlace, ( Card, List Card ) ) -> List String
namesOf ( place, ( first, _ ) ) =
    case place of
        FirstOfTopic topic ->
            [ topic, first.source ]

        _ ->
            [ first.source ]


{-| The cards the page draws, in page order.
-}
shownCardsInOrder : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List Card
shownCardsInOrder model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.concatMap (Tuple.second >> List.concatMap Tuple.second)


{-| The key of the source group that the card leads.
-}
groupKeyOf : { page | groupKeys : Dict String String } -> Card -> String
groupKeyOf model first =
    Maybe.withDefault first.id (Dict.get first.id model.groupKeys)


hasStack : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> String -> Bool
hasStack model id =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.any (\( session, _ ) -> session.session == id)


{-| Where the owner's attention is on a card, held to the shape the card had when
a press not yet released began, where that differs.
-}
placeOf : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe String, typing : Maybe String, typed : Dict String String, pressed : Maybe (Dict String { held | drawn : CardView.Drawn }) } -> Card -> CardView.Place
placeOf model card =
    let
        live : CardView.Place
        live =
            livePlaceOf model card
    in
    case Maybe.map .drawn (Maybe.andThen (Dict.get card.id) model.pressed) of
        Just drawn ->
            if drawn == CardView.drawnAs (answerOf (drawnCard model card)) live then
                live

            else
                CardView.Held drawn live

        Nothing ->
            live


{-| Where the owner's attention is on a card: typing in it, on it, the card to
start with, or elsewhere.
-}
livePlaceOf : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe String, typing : Maybe String, typed : Dict String String } -> Card -> CardView.Place
livePlaceOf model card =
    if model.typing == Just card.id then
        CardView.Typing (Maybe.withDefault "" (Dict.get card.id model.typed))

    else if model.focused == Just card.id then
        CardView.Focused

    else if model.focused == Nothing && startHere model == Just card.id then
        CardView.StartHere

    else
        CardView.NoPlace


{-| The card to start with: the first open card in the order the page draws them.
-}
startHere : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> Maybe String
startHere model =
    shownCardsInOrder model
        |> List.filter (\c -> (drawnCard model c).status == Open)
        |> List.head
        |> Maybe.map .id


{-| How a card is answered: an answer equal to one of its options is picked,
any other answer is typed.
-}
answerOf : Card -> CardView.Answer
answerOf card =
    case card.status of
        Later ->
            CardView.Parked

        Answered ->
            if List.member card.answer card.options then
                CardView.Picked card.answer

            else
                CardView.Typed card.answer

        _ ->
            CardView.Open
