package cc.bgb.tsuxray;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.AtomicFileTest */
public final class AtomicFileTest {
    private static String read(File f) throws Exception {
        return new String(Files.readAllBytes(f.toPath()),
                StandardCharsets.UTF_8);
    }
    private static void eq(String got, String want, String name) {
        if (!want.equals(got)) throw new AssertionError(
                name + ": got <" + got + "> want <" + want + ">");
        System.out.println("PASS " + name);
    }
    public static void main(String[] args) throws Exception {
        File dir = Files.createTempDirectory("atomic-test").toFile();
        File f = new File(dir, "config.toml");
        AtomicFile.write(f, "password = \"old\"\n");
        eq(read(f), "password = \"old\"\n", "create-content");
        AtomicFile.write(f, "password = \"new-longer-value\"\n");
        eq(read(f), "password = \"new-longer-value\"\n", "overwrite-content");
        AtomicFile.write(f, "x\n");
        eq(read(f), "x\n", "shrink-no-tail");
        // No temp residue beside the target after success.
        String[] names = dir.list();
        if (names == null || names.length != 1
                || !"config.toml".equals(names[0])) {
            throw new AssertionError("temp-residue: "
                    + java.util.Arrays.toString(names));
        }
        System.out.println("PASS no-temp-residue");
        // Failure (target is a non-empty directory) must not
        // truncate/destroy what was there, and must throw.
        File sub = new File(dir, "sub");
        if (!sub.mkdir()) throw new AssertionError("mkdir");
        File keep = new File(sub, "keep.txt");
        AtomicFile.write(keep, "keep\n");
        boolean threw = false;
        try {
            AtomicFile.write(sub, "boom\n");
        } catch (Exception e) {
            threw = true;
        }
        if (!threw) throw new AssertionError("dir-target-must-throw");
        eq(read(keep), "keep\n", "failure-keeps-old");
        System.out.println("ALL PASS");
    }
}
