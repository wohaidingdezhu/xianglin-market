import java.io.BufferedInputStream;
import java.io.BufferedOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;

/**
 * 只给候选商品排序。Go 负责筛选在售商品和核对库存，并为本次请求的卖家临时编号。
 * index 是商品在输入列表里的位置，seller 是分组号，二者都不是数据库主键。
 */
public final class FeedRanker {
    private static final int RECOMMENDED = 0;
    private static final int LOOK_AHEAD = 6;

    record Item(int index, int seller, boolean sample, boolean nearby, long created, long price) {}

    static List<Item> rank(List<Item> items, int mode) {
        Comparator<Item> byDate = Comparator.comparingLong(Item::created).reversed();
        // 线上 Go 只发送模式 0。保留 1、2 兼容原协议，常规的最新、低价排序在 Go 完成。
        Comparator<Item> order = switch (mode) {
            case 1 -> byDate;
            case 2 -> Comparator.comparingLong(Item::price).thenComparing(byDate);
            // Boolean 的默认顺序为 false 在前，实发优先，同镇优先需要反转第二个比较器。
            default -> Comparator.comparing(Item::sample)
                    .thenComparing(Item::nearby, Comparator.reverseOrder())
                    .thenComparing(byDate);
        };
        items.sort(order.thenComparingInt(Item::index));
        if (mode == RECOMMENDED) alternateSellers(items);
        return items;
    }

    // 第一件保持不变。从第二件开始，只在相同优先级内向后看最多六件。
    // 例如 A1、A2、A3、B1 变成 A1、B1、A2、A3，A 的三件仍然按时间排列。
    private static void alternateSellers(List<Item> items) {
        for (int i = 1; i < items.size(); i++) {
            Item current = items.get(i);
            if (current.seller() != items.get(i - 1).seller()) continue;

            int end = Math.min(items.size(), i + LOOK_AHEAD + 1);
            for (int j = i + 1; j < end; j++) {
                Item next = items.get(j);
                if (current.sample() != next.sample() || current.nearby() != next.nearby()) break;
                if (current.seller() != next.seller()) {
                    // 将第 j 件移到 i，区间内其他商品向后移动一位。
                    Collections.rotate(items.subList(i, j + 1), 1);
                    break;
                }
            }
        }
    }

    // 和 backend/api/ranker.go 中的写入顺序一致。Go 写入大端整数和单字节布尔值。
    // 进程会反复处理多批请求。标准输出专供二进制结果，调试日志只能写到标准错误。
    public static void main(String[] args) throws IOException {
        var in = new DataInputStream(new BufferedInputStream(System.in));
        var out = new DataOutputStream(new BufferedOutputStream(System.out));
        while (true) {
            int mode = in.read();
            if (mode < 0) return;
            int count = in.readInt();
            var items = new ArrayList<Item>(count);
            for (int i = 0; i < count; i++) {
                items.add(new Item(i, in.readInt(), in.readBoolean(), in.readBoolean(),
                        in.readLong(), in.readLong()));
            }
            for (var item : rank(items, mode)) out.writeInt(item.index());
            out.flush();
        }
    }
}
