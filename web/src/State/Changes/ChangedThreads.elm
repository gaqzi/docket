module State.Changes.ChangedThreads exposing (Mark, marks)

{-| What the owner's changes and their refusals draw on the cards.
UnsentChanges.contents gives what is read here of the queue.
-}

import Dict exposing (Dict)
import State.Changes.Change as Change exposing (Change, Shown)
import State.Changes.Refusals as Refusals exposing (Refusals)
import State.Snapshot as Snapshot exposing (Card, Status(..))


{-| A card as the page draws it while a change or a refusal is on it. It is
sending when the newest change not yet taken is a Send, and locked, so that it
takes no other change, while that Send is still to be taken or refused. A
paused queue locks nothing.
-}
type alias Mark =
    { card : Card
    , unsent : Bool
    , sending : Bool
    , locked : Bool
    , refused : Maybe String
    }


{-| The marks of the cards that have a change or a refusal on them, by card id.
The newest change of a card wins; a card that left the snapshot keeps its state.
A card a landed Send took shows as sent, and one a landed Remove named as
withdrawn. A card that follows one of the cards drawn otherwise than held quotes
it as drawn, and is marked for that.
-}
marks :
    List Card
    ->
        { q
            | landed : List Change
            , pending : List Change
            , paused : Bool
            , refusals : Refusals
        }
    -> Dict String Mark
marks cards queue =
    let
        changes : List Change
        changes =
            queue.landed ++ queue.pending

        shows : Dict String Shown
        shows =
            changes
                |> List.filter (not << takesAsSent)
                |> List.map (\c -> ( c.card, c.shows ))
                |> Dict.fromList

        sent : List String
        sent =
            List.concatMap Change.sentCards queue.landed

        removed : List String
        removed =
            List.concatMap Change.removedCards queue.landed

        unsent : Dict String Bool
        unsent =
            queue.pending
                |> List.concatMap
                    (\c ->
                        if takesAsSent c then
                            List.map (\card -> ( card, True )) (Change.sentCards c)

                        else
                            [ ( c.card, False ) ]
                    )
                |> Dict.fromList

        drawn : Card -> Card
        drawn card =
            let
                shown : Card
                shown =
                    Maybe.withDefault card (Maybe.map (laidOver card) (Dict.get card.id shows))
            in
            if List.member card.id sent && not (Snapshot.isGone shown) then
                { shown | status = Sent }

            else if List.member card.id removed && not (Snapshot.isGone shown) then
                { shown | status = Withdrawn }

            else
                shown

        held : Dict String Card
        held =
            Dict.fromList (List.map (\card -> ( card.id, card )) cards)

        requoted : Card -> Maybe Snapshot.Quote
        requoted card =
            card.follows
                |> Maybe.andThen (\quote -> Dict.get quote.card held)
                |> Maybe.andThen
                    (\followed ->
                        let
                            now : Card
                            now =
                                drawn followed
                        in
                        if now == followed then
                            Nothing

                        else
                            Just (quoteOf now)
                    )

        markOf : Card -> Maybe ( String, Mark )
        markOf card =
            let
                sendingCard : Bool
                sendingCard =
                    Dict.get card.id unsent == Just True

                quote : Maybe Snapshot.Quote
                quote =
                    requoted card

                shownCard : Card
                shownCard =
                    drawn card

                mark : Mark
                mark =
                    { card =
                        case quote of
                            Just _ ->
                                { shownCard | follows = quote }

                            Nothing ->
                                shownCard
                    , unsent = Dict.member card.id unsent
                    , sending = sendingCard
                    , locked = sendingCard && not queue.paused
                    , refused = Refusals.why (Change.OnCard card.id) queue.refusals
                    }
            in
            if Dict.member card.id shows || List.member card.id sent || List.member card.id removed || mark.unsent || mark.refused /= Nothing || quote /= Nothing then
                Just ( card.id, mark )

            else
                Nothing
    in
    if List.isEmpty changes && queue.refusals == Refusals.empty then
        Dict.empty

    else
        Dict.fromList (List.filterMap markOf cards)


{-| Whether the cards the change takes then show as sent.
-}
takesAsSent : Change -> Bool
takesAsSent c =
    Maybe.map .shownAs (Change.about c.action).takes == Just Sent


{-| What a follow-up quotes of the card.
-}
quoteOf : Card -> Snapshot.Quote
quoteOf card =
    { card = card.id
    , question = card.question
    , answer =
        if card.status == Answered || card.status == Sent then
            card.answer

        else
            ""
    }


laidOver : Card -> Shown -> Card
laidOver card shown =
    if Snapshot.isGone card then
        card

    else
        { card | status = shown.status, answer = shown.answer }
