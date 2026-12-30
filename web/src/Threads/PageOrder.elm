module Threads.PageOrder exposing (Group, Layout(..), PageOrder, decoder, empty, encode, groupKeys, updateKeeping)

{-| The order the page keeps: project, then session id, then source groups
(the source and the ids of its cards). It is held in memory only. A project,
stack, group or card that appears goes after every one of its kind already
shown, so the card the owner is answering does not move. The cards of a group
have the same source, topic and briefing. In the first layout of a page, a
follow-up that appears together with the thread it continues goes right after
that thread, in a group of its own.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)
import State.Snapshot as Snapshot


type alias PageOrder =
    List ( String, List ( String, List Group ) )


{-| Cards of one source that stand together. set names the set they are of,
which a fold and the keys' stop on its briefing are kept for: it stays when the
set's first cards go. follows is the thread a follow-up was put under, when it
was.
-}
type alias Group =
    { source : String
    , set : String
    , ids : List String
    , follows : Maybe String
    }


{-| FirstLayout lays out a page that is being opened, LaterLayout one that is
open, where nothing new is put under a thread.
-}
type Layout
    = FirstLayout
    | LaterLayout


empty : PageOrder
empty =
    []


{-| The order as the report keeps it, so a restored page draws it as the owner saw it.
-}
encode : PageOrder -> Encode.Value
encode order =
    Encode.list
        (\( project, stacks ) ->
            Encode.object
                [ ( "project", Encode.string project )
                , ( "stacks"
                  , Encode.list
                        (\( session, groupList ) ->
                            Encode.object
                                [ ( "session", Encode.string session )
                                , ( "groups"
                                  , Encode.list
                                        (\group ->
                                            Encode.object
                                                ([ ( "source", Encode.string group.source )
                                                 , ( "set", Encode.string group.set )
                                                 , ( "ids", Encode.list Encode.string group.ids )
                                                 ]
                                                    ++ (group.follows |> Maybe.map (\thread -> [ ( "follows", Encode.string thread ) ]) |> Maybe.withDefault [])
                                                )
                                        )
                                        groupList
                                  )
                                ]
                        )
                        stacks
                  )
                ]
        )
        order


decoder : Decoder PageOrder
decoder =
    Decode.list
        (Decode.map2 Tuple.pair
            (Decode.field "project" Decode.string)
            (Decode.field "stacks"
                (Decode.list
                    (Decode.map2 Tuple.pair
                        (Decode.field "session" Decode.string)
                        (Decode.field "groups"
                            (Decode.list
                                (Decode.map4 Group
                                    (Decode.field "source" Decode.string)
                                    -- missing on a page saved before sets were kept
                                    (Decode.oneOf [ Decode.field "set" Decode.string, Decode.succeed "" ])
                                    (Decode.field "ids" (Decode.list Decode.string))
                                    -- missing on a group under no thread, and on a page saved before there were any
                                    (Decode.maybe (Decode.field "follows" Decode.string))
                                )
                            )
                        )
                    )
                )
            )
        )


threadsOf : Snapshot.Session -> List Snapshot.Card
threadsOf session =
    List.filter (not << Snapshot.isGone) session.cards


{-| Brings the order up to the sessions: a session without threads is dropped, and
what is new is added after what stays, in the snapshot's order, laid out as the
layout says. The stacks named by project and session stay, or are added,
whatever the snapshot holds of them.
-}
updateKeeping : Layout -> List ( String, String ) -> List Snapshot.Session -> PageOrder -> PageOrder
updateKeeping layout keep sessions order =
    let
        kept : Snapshot.Session -> Bool
        kept s =
            List.member ( s.project, s.session ) keep

        onBoard : List ( ( String, String ), List Snapshot.Card )
        onBoard =
            List.filterMap
                (\s ->
                    if Snapshot.hasThreads s || kept s then
                        Just ( ( s.project, s.session ), threadsOf s )

                    else
                        Nothing
                )
                sessions

        live : List ( ( String, String ), List Snapshot.Card )
        live =
            onBoard
                ++ (keep
                        |> List.filter (\key -> not (List.any (\( held, _ ) -> held == key) onBoard))
                        |> List.map (\key -> ( key, [] ))
                   )

        projects : List String
        projects =
            shownFirst (List.map Tuple.first order)
                (unique (List.map .project sessions ++ List.map Tuple.first keep)
                    |> List.filter (\project -> List.any (\( ( held, _ ), _ ) -> held == project) live)
                )
    in
    List.map
        (\project ->
            ( project
            , lane layout
                (Maybe.withDefault [] (lookup project order))
                (live
                    |> List.filter (\( ( held, _ ), _ ) -> held == project)
                    |> List.map (\( ( _, id ), cards ) -> ( id, cards ))
                )
            )
        )
        projects


{-| For every card id in the order, the key of its group, which tells the group
apart from every other. A group keeps the key one of its cards had; one with
none takes its first card's id. Kept keys are given out first, and a key already
taken is lengthened until it is not. A new group also takes no key that was in
use before, so it is not mistaken for the group that had it.
-}
groupKeys : Dict String String -> PageOrder -> Dict String String
groupKeys previous order =
    let
        cardIds : List (List String)
        cardIds =
            order
                |> List.concatMap Tuple.second
                |> List.concatMap Tuple.second
                |> List.map .ids

        had : List String -> Maybe String
        had ids =
            List.head (List.filterMap (\id -> Dict.get id previous) ids)

        kept : List ( String, List String )
        kept =
            List.filterMap (\ids -> Maybe.map (\key -> ( key, ids )) (had ids)) cardIds

        new : List ( String, List String )
        new =
            cardIds
                |> List.filter (\ids -> had ids == Nothing)
                |> List.filterMap (\ids -> Maybe.map (\first -> ( first, ids )) (List.head ids))
    in
    List.foldl giveKey ( Set.empty, Dict.empty ) kept
        |> Tuple.mapFirst (Set.union (Set.fromList (Dict.values previous)))
        |> (\given -> List.foldl giveKey given new)
        |> Tuple.second


giveKey : ( String, List String ) -> ( Set String, Dict String String ) -> ( Set String, Dict String String )
giveKey ( wanted, ids ) ( taken, keys ) =
    let
        key : String
        key =
            unused taken wanted
    in
    ( Set.insert key taken
    , List.foldl (\id -> Dict.insert id key) keys ids
    )


unused : Set String -> String -> String
unused taken key =
    if Set.member key taken then
        unused taken (key ++ "'")

    else
        key


lane : Layout -> List ( String, List Group ) -> List ( String, List Snapshot.Card ) -> List ( String, List Group )
lane layout stacks members =
    shownFirst (List.map Tuple.first stacks) (List.map Tuple.first members)
        |> List.filterMap
            (\id ->
                members
                    |> List.filter (\( member, _ ) -> member == id)
                    |> List.head
                    |> Maybe.map (\( _, cards ) -> ( id, groups layout (Maybe.withDefault [] (lookup id stacks)) cards ))
            )


{-| The shown groups without the cards that went, then the new cards: grouped
by topic, source and briefing in order of first appearance, the groups of a
topic and of a source one after another, each group placed in turn against the
stack as it stands, joining the last group when that has its source, topic and
briefing and otherwise opening a group at the end. In the first layout, a new card that continues another new card is
left out of that and put under its thread afterwards.
-}
groups : Layout -> List Group -> List Snapshot.Card -> List Group
groups layout shown cards =
    let
        kept : List Group
        kept =
            shown
                |> List.map (\group -> { group | ids = List.filter (\id -> List.any (\c -> c.id == id) cards) group.ids })
                |> List.filter (\group -> not (List.isEmpty group.ids))
                |> withSets (standsAs cards)

        placed : List String
        placed =
            List.concatMap .ids kept

        new : List Snapshot.Card
        new =
            List.filter (\c -> not (List.member c.id placed)) cards

        continuesNew : Snapshot.Card -> Bool
        continuesNew card =
            layout == FirstLayout && List.any (\c -> Maybe.map .card card.follows == Just c.id) new

        ( followUps, others ) =
            List.partition continuesNew new

        stacked : List Group
        stacked =
            byTopic others
                |> List.concatMap (gathered .source)
                |> List.concatMap (gathered .briefing)
                |> List.filterMap groupOf
                |> List.foldl (place (standsAs cards)) kept
    in
    putFollowUps (standsAs cards) followUps (List.map .id others) stacked


{-| The stack with the follow-ups of the threads under them, in their order, each
with its own follow-ups under it in turn.
-}
putFollowUps : (List String -> Maybe ( String, String )) -> List Snapshot.Card -> List String -> List Group -> List Group
putFollowUps standing followUps threads stack =
    case threads of
        thread :: later ->
            let
                own : List Snapshot.Card
                own =
                    List.filter (\c -> Maybe.map .card c.follows == Just thread) followUps
            in
            -- from the last, as each goes in right after the thread
            putFollowUps standing followUps (List.map .id own ++ later) (List.foldr (putAfter standing thread) stack own)

        [] ->
            stack


{-| The stack with the follow-up right after its thread, in a group of its own,
which splits the thread's group when cards come after the thread there. It is
of the set of a group that stands as it does, when there is one.
-}
putAfter : (List String -> Maybe ( String, String )) -> String -> Snapshot.Card -> List Group -> List Group
putAfter standing thread followUp stack =
    let
        own : Group
        own =
            joining standing stack stack { source = followUp.source, set = followUp.id, ids = [ followUp.id ], follows = Just thread }
    in
    List.concatMap
        (\group ->
            case List.filter (\( _, id ) -> id == thread) (List.indexedMap Tuple.pair group.ids) of
                ( index, _ ) :: _ ->
                    { group | ids = List.take (index + 1) group.ids }
                        :: own
                        :: (case List.drop (index + 1) group.ids of
                                [] ->
                                    []

                                rest ->
                                    [ { group | ids = rest, follows = Nothing } ]
                           )

                [] ->
                    [ group ]
        )
        stack


{-| The group, in the set of the first of the others that has its source and
stands as it does. When none does it is in a set of its own, whose name no group
of the stack has: a card that comes back finds its id naming the set it left.
-}
joining : (List String -> Maybe ( String, String )) -> List Group -> List Group -> Group -> Group
joining standing stack others group =
    others
        |> List.filter (\other -> other.source == group.source && standing other.ids == standing group.ids)
        |> List.head
        |> Maybe.map .set
        |> Maybe.withDefault (unused (Set.fromList (List.map .set stack)) group.set)
        |> (\set -> { group | set = set })


{-| The groups with the sets a page saved before sets were kept has no names
for. A group there could hold several briefings, so it is split where the
briefing changes. A follow-up under its thread is of the set of a group that
stands as it does; any other group is only of that of the nearest one above that
is not such a follow-up.
-}
withSets : (List String -> Maybe ( String, String )) -> List Group -> List Group
withSets standing saved =
    let
        isUnderThread : Group -> Bool
        isUnderThread group =
            List.any (\other -> List.any (\id -> group.follows == Just id) other.ids) saved

        add : Group -> List Group -> List Group
        add group stack =
            if group.set /= "" then
                stack ++ [ group ]

            else
                let
                    others : List Group
                    others =
                        if isUnderThread group then
                            stack

                        else
                            List.filter (not << isUnderThread) stack |> List.reverse |> List.take 1
                in
                stack ++ [ joining standing stack others { group | set = String.concat (List.take 1 group.ids) } ]
    in
    saved
        |> List.concatMap
            (\group ->
                if group.set == "" then
                    List.map (\ids -> { group | ids = ids }) (List.foldr (joinRun standing) [] group.ids)

                else
                    [ group ]
            )
        |> List.foldl add []


{-| The card at the head of the runs of cards that stand alike: in the first run
when it stands as that does, and otherwise in a run of its own.
-}
joinRun : (List String -> Maybe ( String, String )) -> String -> List (List String) -> List (List String)
joinRun standing id runs =
    case runs of
        run :: later ->
            if standing run == standing [ id ] then
                (id :: run) :: later

            else
                [ id ] :: runs

        [] ->
            [ [ id ] ]


{-| What a group stands as beside its source: the topic and briefing of its
first card.
-}
standsAs : List Snapshot.Card -> List String -> Maybe ( String, String )
standsAs cards ids =
    cards
        |> List.filter (\c -> List.head ids == Just c.id)
        |> List.head
        |> Maybe.map (\c -> ( c.topic, c.briefing ))


{-| The stack with the group at its end: in the last group when that stands as it
does and is no follow-up, and otherwise after it. There it is of the last group's
set when it stands as that does, unless that is a follow-up that repeats a
briefing from above another set.
-}
place : (List String -> Maybe ( String, String )) -> Group -> List Group -> List Group
place standing group stack =
    case List.reverse stack of
        last :: before ->
            if last.follows == Nothing && last.source == group.source && standing last.ids == standing group.ids then
                List.reverse ({ last | ids = last.ids ++ group.ids } :: before)

            else if isBeyondOthers last.set before then
                stack ++ [ joining standing stack [] group ]

            else
                stack ++ [ joining standing stack [ last ] group ]

        [] ->
            [ group ]


{-| Whether the set has a group above another set's, among these groups, nearest
first.
-}
isBeyondOthers : String -> List Group -> Bool
isBeyondOthers set above =
    case above of
        near :: further ->
            if near.set == set then
                isBeyondOthers set further

            else
                List.any (\group -> group.set == set) further

        [] ->
            False


{-| The cards of each topic, in order of first appearance. Those without a topic
go by source instead, each where its first card came.
-}
byTopic : List Snapshot.Card -> List (List Snapshot.Card)
byTopic =
    gathered
        (\c ->
            if c.topic == "" then
                ( "", c.source )

            else
                ( c.topic, "" )
        )


{-| The cards of each value, in order of first appearance.
-}
gathered : (Snapshot.Card -> a) -> List Snapshot.Card -> List (List Snapshot.Card)
gathered value cards =
    unique (List.map value cards)
        |> List.map (\one -> List.filter (\c -> value c == one) cards)


{-| The group of cards of one source, topic and briefing; none of no cards.
-}
groupOf : List Snapshot.Card -> Maybe Group
groupOf cards =
    List.head cards
        |> Maybe.map (\first -> { source = first.source, set = first.id, ids = List.map .id cards, follows = Nothing })


{-| The names already shown that are still present, then the new ones.
-}
shownFirst : List String -> List String -> List String
shownFirst shown present =
    let
        kept : List String
        kept =
            List.filter (\name -> List.member name present) shown
    in
    kept ++ List.filter (\name -> not (List.member name kept)) present


unique : List a -> List a
unique =
    List.foldl
        (\name found ->
            if List.member name found then
                found

            else
                found ++ [ name ]
        )
        []


lookup : String -> List ( String, a ) -> Maybe a
lookup key pairs =
    pairs
        |> List.filter (\( k, _ ) -> k == key)
        |> List.head
        |> Maybe.map Tuple.second
