package matchmaking

import (
	"main/matchmaker/internal/ELO"
	"main/matchmaker/internal/model"
)

func CheckMatch(QueueEntry1, QueueEntry2 model.QueueEntry, acceptableDifference float64) bool {

	chance := ELO.CalcChance(
		QueueEntry1.ELO,
		QueueEntry2.ELO,
	)

	return chance >= 0.5-acceptableDifference &&
		chance <= 0.5+acceptableDifference

}
